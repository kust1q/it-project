package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jmoiron/sqlx"

	"project/internal/domain/entity"
	"project/internal/repository/postgres"
	"project/internal/services/admin"
)

func TestAllergenAdminIntegration(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	db, err := sqlx.ConnectContext(ctx, "postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	tx, err := db.BeginTxx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()

	prefix := fmt.Sprintf("test_allergen_%d_", time.Now().UnixNano())
	repo := postgres.NewAllergenRepository(tx)
	service := admin.NewAllergenService(repo)
	router := gin.New()
	h := New(nil, nil, nil, slog.Default(), time.Hour, false)

	h.RegisterAllergenAdmin(router, service, func(c *gin.Context) {
		if c.GetHeader("X-Test-Access") != "allowed" {
			c.AbortWithStatus(http.StatusUnauthorized)
			return
		}
		c.Next()
	})

	const base = "/api/v1/admin/allergens"
	request := func(method, path, body string, status int, allowed bool) *httptest.ResponseRecorder {
		t.Helper()
		if _, err := tx.ExecContext(ctx, "SAVEPOINT allergen_request"); err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(method, path, bytes.NewBufferString(body)).WithContext(ctx)
		req.Header.Set("Content-Type", "application/json")
		if allowed {
			req.Header.Set("X-Test-Access", "allowed")
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		if w.Code != status {
			t.Fatalf("%s %s: got %d, want %d: %s", method, path, w.Code, status, w.Body.String())
		}
		if status >= http.StatusBadRequest {
			if _, err := tx.ExecContext(ctx, "ROLLBACK TO SAVEPOINT allergen_request"); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := tx.ExecContext(ctx, "RELEASE SAVEPOINT allergen_request"); err != nil {
			t.Fatal(err)
		}
		return w
	}
	decode := func(w *httptest.ResponseRecorder, value any) {
		t.Helper()
		if err := json.Unmarshal(w.Body.Bytes(), value); err != nil {
			t.Fatal(err)
		}
	}
	checkError := func(w *httptest.ResponseRecorder, code string) {
		t.Helper()
		var value struct {
			Error struct {
				Code    string `json:"code"`
				Message string `json:"message"`
			} `json:"error"`
		}
		decode(w, &value)
		if value.Error.Code != code || value.Error.Message == "" {
			t.Fatalf("unexpected error: %s", w.Body.String())
		}
	}
	create := func(name string) entity.Allergen {
		t.Helper()
		var item entity.Allergen
		decode(request(http.MethodPost, base, fmt.Sprintf(`{"name":%q}`, name), http.StatusCreated, true), &item)
		if item.ID <= 0 || item.Name != strings.TrimSpace(name) {
			t.Fatalf("unexpected created allergen: %+v", item)
		}
		return item
	}

	t.Log("middleware is applied to every route")
	for _, r := range []struct{ method, path string }{
		{http.MethodGet, base}, {http.MethodGet, base + "/1"},
		{http.MethodPost, base}, {http.MethodPatch, base + "/1"},
		{http.MethodDelete, base + "/1"},
	} {
		request(r.method, r.path, `{"name":"forbidden"}`, http.StatusUnauthorized, false)
	}

	t.Log("create, get, update and duplicate names")
	first := create("  " + prefix + "A  ")
	second := create(prefix + "Z")
	path := fmt.Sprintf("%s/%d", base, first.ID)
	var got entity.Allergen
	decode(request(http.MethodGet, path, "", http.StatusOK, true), &got)
	if got != first {
		t.Fatalf("unexpected allergen: %+v", got)
	}
	checkError(request(http.MethodPost, base, fmt.Sprintf(`{"name":%q}`, first.Name), http.StatusConflict, true), "allergen_name_exists")
	checkError(request(http.MethodPatch, path, fmt.Sprintf(`{"name":%q}`, second.Name), http.StatusConflict, true), "allergen_name_exists")
	first.Name = prefix + "B"
	decode(request(http.MethodPatch, path, fmt.Sprintf(`{"name":%q}`, first.Name), http.StatusOK, true), &got)
	if got != first {
		t.Fatalf("unexpected updated allergen: %+v", got)
	}

	t.Log("search, ordering, pagination and empty page")
	for _, order := range []struct {
		name string
		ids  []int64
	}{
		{"", []int64{first.ID, second.ID}},
		{"name", []int64{first.ID, second.ID}},
		{"-name", []int64{second.ID, first.ID}},
	} {
		for i, id := range order.ids {
			query := fmt.Sprintf("%s?search=%s&sort=%s&page=%d&limit=1", base, url.QueryEscape(strings.ToUpper(prefix)), order.name, i+1)
			var page entity.AllergenPage
			decode(request(http.MethodGet, query, "", http.StatusOK, true), &page)
			if len(page.Items) != 1 || page.Items[0].ID != id || page.Page != i+1 || page.Limit != 1 {
				t.Fatalf("unexpected page: %+v", page)
			}
		}
	}
	var empty entity.AllergenPage
	decode(request(http.MethodGet, base+"?search="+prefix+"&page=3&limit=1", "", http.StatusOK, true), &empty)
	if empty.Items == nil || len(empty.Items) != 0 {
		t.Fatalf("expected empty array, got %+v", empty)
	}

	t.Log("invalid request parameters")
	for _, body := range []string{`{}`, `{"name":"   "}`, `{"name":null}`, `{"name":`, `{"name":"\u0000"}`} {
		checkError(request(http.MethodPost, base, body, http.StatusBadRequest, true), "invalid_request")
	}
	checkError(request(http.MethodPatch, path, `{}`, http.StatusBadRequest, true), "invalid_request")
	for _, suffix := range []string{"?sort=bad", "?page=0", "?page=abc", "?limit=101", "/0", "/abc"} {
		checkError(request(http.MethodGet, base+suffix, "", http.StatusBadRequest, true), "invalid_request")
	}

	t.Log("foreign-key restriction protects an allergen in use")
	var ingredientID int64
	if err := tx.GetContext(ctx, &ingredientID, `
		INSERT INTO ingredients (name, calories, protein, fat, carbohydrates)
		VALUES ($1, 100, 2, 3, 4)
		RETURNING id
	`, prefix+"Ingredient"); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO ingredient_allergens (ingredient_id, allergen_id)
		VALUES ($1, $2)
	`, ingredientID, first.ID); err != nil {
		t.Fatal(err)
	}
	checkError(request(http.MethodDelete, path, "", http.StatusConflict, true), "allergen_in_use")
	var exists bool
	if err := tx.GetContext(ctx, &exists, `
		SELECT EXISTS (
			SELECT 1 FROM ingredient_allergens ia
			JOIN allergens a ON a.id = ia.allergen_id
			WHERE ia.ingredient_id = $1 AND a.id = $2
		)
	`, ingredientID, first.ID); err != nil || !exists {
		t.Fatalf("allergen or link lost: exists=%v, err=%v", exists, err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM ingredient_allergens WHERE ingredient_id = $1 AND allergen_id = $2`, ingredientID, first.ID); err != nil {
		t.Fatal(err)
	}

	t.Log("delete and not-found responses")
	request(http.MethodDelete, path, "", http.StatusNoContent, true)
	checkError(request(http.MethodGet, path, "", http.StatusNotFound, true), "not_found")
	checkError(request(http.MethodPatch, path, `{"name":"missing"}`, http.StatusNotFound, true), "not_found")
	checkError(request(http.MethodDelete, path, "", http.StatusNotFound, true), "not_found")
	if err := tx.GetContext(ctx, &exists, "SELECT EXISTS (SELECT 1 FROM allergens WHERE id = $1)", first.ID); err != nil || exists {
		t.Fatalf("allergen not deleted: exists=%v, err=%v", exists, err)
	}
}
