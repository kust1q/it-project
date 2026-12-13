package handler

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jmoiron/sqlx"

	"project/internal/config"
	"project/internal/domain/entity"
	"project/internal/repository/postgres"
	"project/internal/services/showcase"
)

func TestRestaurantAdminIntegration(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	root, err := sqlx.Connect("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	schema := fmt.Sprintf("restaurant_test_%d", time.Now().UnixNano())
	if _, err := root.Exec("CREATE SCHEMA " + schema); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if _, err := root.Exec("DROP SCHEMA " + schema + " CASCADE"); err != nil {
			t.Errorf("schema cleanup: %v", err)
		}
	}()
	testDSN := dsn + " search_path=" + schema
	if strings.HasPrefix(dsn, "postgres://") || strings.HasPrefix(dsn, "postgresql://") {
		u, err := url.Parse(dsn)
		if err != nil {
			t.Fatal(err)
		}
		q := u.Query()
		q.Set("search_path", schema)
		u.RawQuery = q.Encode()
		testDSN = u.String()
	}
	db, err := sqlx.Connect("postgres", testDSN)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	files, err := filepath.Glob("../../migrations/*.up.sql")
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(string(data)); err != nil {
			t.Fatal(err)
		}
	}
	gin.SetMode(gin.TestMode)
	repo := postgres.NewRepository(db)
	router := New(Dependencies{Admin: catalogTestAdmin{id: 1}, Showcase: showcase.New(repo)}, config.AdminConfig{}, slog.Default()).InitRouters()
	request := func(method, path, body string, authorized bool, want int) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if authorized {
			req.AddCookie(&http.Cookie{Name: sessionCookie, Value: "test-session"})
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		if w.Code != want {
			t.Fatalf("%s %s: got %d, want %d: %s", method, path, w.Code, want, w.Body.String())
		}
		return w
	}
	get := func(path string, authorized bool) restaurantResponse {
		t.Helper()
		var value restaurantResponse
		if err := json.Unmarshal(request(http.MethodGet, path, "", authorized, 200).Body.Bytes(), &value); err != nil {
			t.Fatal(err)
		}
		return value
	}
	const admin = "/api/v1/admin/info"
	const public = "/api/v1/public/info"
	const first = `{"name":"Restaurant","description":"Description","address":"Address","contacts":[{"type":"phone","value":"123"},{"type":"email","value":"mail@example.com"}],"working_time":[{"day_of_week":1,"open_time":"09:00","close_time":"22:00"}]}`
	request(http.MethodGet, public, "", false, 404)
	request(http.MethodGet, admin, "", true, 404)
	request(http.MethodPatch, admin, first, false, 401)
	request(http.MethodPatch, admin, `{"name":"Restaurant","working_time":[]}`, true, 400)
	request(http.MethodPatch, admin, first, true, 201)
	original := get(public, false)
	if original.ID <= 0 || original.Name != "Restaurant" || original.Description != "Description" || original.Address != "Address" ||
		len(original.Contacts) != 2 || original.Contacts[0].Value != "123" || len(original.WorkingTime) != 1 || original.WorkingTime[0].OpenTime != "09:00:00" {
		t.Fatalf("unexpected initial restaurant: %+v", original)
	}
	if _, err := db.Exec(`INSERT INTO restaurant_photos (restaurant_id, object_key) VALUES ($1, 'test-photo')`, original.ID); err != nil {
		t.Fatal(err)
	}
	const second = `{"name":"Updated","description":"New description","address":"New address","contacts":[{"type":"website","value":"https://example.com"}],"working_time":[{"day_of_week":2,"open_time":"10:00:00","close_time":"24:00"}]}`
	request(http.MethodPatch, admin, second, true, 200)
	updated := get(public, false)
	if updated.ID != original.ID || updated.Name != "Updated" || updated.Description != "New description" || updated.Address != "New address" ||
		len(updated.Contacts) != 1 || updated.Contacts[0].Type != "website" || len(updated.WorkingTime) != 1 || updated.WorkingTime[0].DayOfWeek != 2 ||
		updated.WorkingTime[0].CloseTime != "24:00:00" || len(updated.Photos) != 1 || updated.Photos[0].ObjectKey != "test-photo" {
		t.Fatalf("unexpected updated restaurant: %+v", updated)
	}
	request(http.MethodPatch, admin, `{"description":"Description only"}`, true, 200)
	patched := get(public, false)
	if patched.Name != updated.Name || patched.Address != updated.Address || patched.Description != "Description only" ||
		len(patched.Contacts) != 1 || patched.Contacts[0] != updated.Contacts[0] || len(patched.WorkingTime) != 1 || patched.WorkingTime[0] != updated.WorkingTime[0] {
		t.Fatalf("omitted restaurant fields changed: %+v", patched)
	}
	updated = patched
	request(http.MethodPatch, admin, `{"name":"Bad","address":"Address","contacts":[],"working_time":[{"day_of_week":2,"open_time":"22:00","close_time":"09:00"}]}`, true, 400)
	if _, err := db.Exec(`ALTER TABLE restaurant_working_time ADD CHECK (day_of_week <> 3)`); err != nil {
		t.Fatal(err)
	}
	request(http.MethodPatch, admin, `{"name":"Rollback","address":"Address","contacts":[],"working_time":[{"day_of_week":3,"open_time":"09:00","close_time":"22:00"}]}`, true, 400)
	afterFailure := get(public, false)
	if afterFailure.Name != updated.Name || afterFailure.Description != updated.Description || afterFailure.Address != updated.Address ||
		len(afterFailure.Contacts) != 1 || afterFailure.Contacts[0] != updated.Contacts[0] || len(afterFailure.WorkingTime) != 1 || afterFailure.WorkingTime[0] != updated.WorkingTime[0] || len(afterFailure.Photos) != 1 {
		t.Fatalf("failed write was not rolled back: %+v", afterFailure)
	}
	request(http.MethodPatch, admin, `{"contacts":[],"working_time":[]}`, true, 200)
	cleared := get(public, false)
	if cleared.ID != original.ID || cleared.Contacts == nil || len(cleared.Contacts) != 0 || cleared.WorkingTime == nil || len(cleared.WorkingTime) != 0 || len(cleared.Photos) != 1 {
		t.Fatalf("unexpected cleared restaurant: %+v", cleared)
	}
	var count int
	if err := db.Get(&count, `SELECT count(*) FROM restaurant`); err != nil || count != 1 {
		t.Fatalf("restaurant count=%d, error=%v", count, err)
	}

	t.Run("home responds while dish of day lock is held", func(t *testing.T) {
		var dishID int64
		if err := db.Get(&dishID, `
  WITH category AS (INSERT INTO categories(name) VALUES ('Menu') RETURNING id)
  INSERT INTO dishes(category_id, name, portion_weight, price)
  SELECT id, 'Yesterday', 100, 100 FROM category RETURNING id`); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(`INSERT INTO dish_of_day(dish_id, selected_at) VALUES ($1, now() - interval '24 hours')`, dishID); err != nil {
			t.Fatal(err)
		}
		tx, err := db.Beginx()
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback()
		if _, err := tx.Exec(`SELECT pg_advisory_xact_lock(73194821)`); err != nil {
			t.Fatal(err)
		}

		ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
		defer cancel()
		req := httptest.NewRequest(http.MethodGet, "/api/v1/public/home", nil).WithContext(ctx)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		var home homeResponse
		if err := json.Unmarshal(w.Body.Bytes(), &home); err != nil || w.Code != http.StatusOK || home.DishOfDay != nil {
			t.Fatalf("home with selection lock held: status=%d body=%s err=%v", w.Code, w.Body, err)
		}

		if err := tx.Rollback(); err != nil {
			t.Fatal(err)
		}
		request(http.MethodGet, "/api/v1/public/home", "", false, 200)
		var count int
		if err := db.Get(&count, `SELECT count(*) FROM dish_of_day`); err != nil || count != 0 {
			t.Fatalf("old selection was not cleared: count=%d err=%v", count, err)
		}
		selection := entity.DishDaySelection{DishID: dishID, SelectedAt: time.Now()}
		if saved, err := repo.UpsertDishDay(t.Context(), selection); err != nil || !saved {
			t.Fatalf("available candidate was not saved: saved=%v err=%v", saved, err)
		}
		if _, err := db.Exec(`UPDATE dishes SET is_archived=true WHERE id=$1`, dishID); err != nil {
			t.Fatal(err)
		}
		if saved, err := repo.UpsertDishDay(t.Context(), selection); err != nil || saved {
			t.Fatalf("archived candidate was saved: saved=%v err=%v", saved, err)
		}

	})

}
