package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/lib/pq"
	"golang.org/x/crypto/bcrypt"

	"project/internal/config"
	"project/internal/domain/entity"
	"project/internal/repository/postgres"
	"project/internal/services/allergens"
	"project/internal/services/auth"
	"project/internal/services/catalog"
	"project/internal/services/ingredients"
	"project/internal/services/menu"
)

func TestDishNutritionIntegration(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set; apply all migrations")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	db, err := sqlx.ConnectContext(ctx, "postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	prefix := fmt.Sprintf("test_nutrition_%d_", time.Now().UnixNano())
	var id int64
	const password = "nutrition-test-only-password"
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	var actor int64
	if err := db.GetContext(ctx, &actor, `INSERT INTO admins(login,password_hash) VALUES($1,$2) RETURNING id`, prefix+"admin", string(hash)); err != nil {
		t.Fatal(err)
	}
	defer func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		tx, err := db.BeginTxx(cleanup, nil)
		if err != nil {
			t.Errorf("cleanup: %v", err)
			return
		}
		defer tx.Rollback()
		if _, err = tx.ExecContext(cleanup, `SELECT set_config('app.current_admin_id',$1,true)`, fmt.Sprint(actor)); err != nil {
			t.Errorf("cleanup actor: %v", err)
			return
		}
		if _, err = tx.ExecContext(cleanup, `DELETE FROM dish_views WHERE dish_id=$1`, id); err != nil {
			t.Errorf("view cleanup: %v", err)
			return
		}
		for _, q := range []string{`DELETE FROM dishes WHERE strpos(name,$1)=1`, `DELETE FROM ingredients WHERE strpos(name,$1)=1`, `DELETE FROM categories WHERE strpos(name,$1)=1`} {
			if _, err = tx.ExecContext(cleanup, q, prefix); err != nil {
				t.Errorf("cleanup: %v", err)
				return
			}
		}
		for _, q := range []string{`DELETE FROM audit_log WHERE admin_id=$1`, `DELETE FROM admins WHERE id=$1`} {
			if _, err = tx.ExecContext(cleanup, q, actor); err != nil {
				t.Errorf("cleanup: %v", err)
				return
			}
		}
		if err = tx.Commit(); err != nil {
			t.Errorf("cleanup commit: %v", err)
		}
	}()
	repo := postgres.NewRepository(db)
	authService := auth.New(repo, &catalogTestSessions{sessions: map[string]int64{}}, time.Hour)
	catalogService := catalog.New(repo)
	h := New(Dependencies{
		Menu:        menu.New(repo, slog.Default()),
		Admin:       authService,
		Dishes:      catalogService,
		Categories:  catalogService,
		Allergens:   allergens.New(repo),
		Ingredients: ingredients.New(repo),
	}, config.AdminConfig{SessionTTL: time.Hour}, slog.Default())
	router := h.InitRouters()
	const base = "/api/v1/admin"
	var cookie *http.Cookie
	request := func(method, path, body string, status int, auth bool) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, path, bytes.NewBufferString(body)).WithContext(ctx)
		r.Header.Set("Content-Type", "application/json")
		if auth && cookie != nil {
			r.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		if w.Code != status {
			t.Fatalf("%s %s: got %d want %d: %s", method, path, w.Code, status, w.Body.String())
		}
		return w
	}
	decode := func(w *httptest.ResponseRecorder, dst any) {
		t.Helper()
		if err := json.Unmarshal(w.Body.Bytes(), dst); err != nil {
			t.Fatal(err)
		}
	}
	login := request("POST", base+"/login", fmt.Sprintf(`{"login":%q,"password":%q}`, prefix+"admin", password), 204, false)
	for _, c := range login.Result().Cookies() {
		if c.Name == "admin_session" {
			cookie = c
		}
	}
	if cookie == nil {
		t.Fatal("missing session cookie")
	}
	create := func(resource, body string) int64 {
		t.Helper()
		var result struct {
			ID int64 `json:"id"`
		}
		decode(request("POST", base+"/"+resource, body, 201, true), &result)
		if result.ID <= 0 {
			t.Fatal("missing ID")
		}
		return result.ID
	}
	category := create("categories", fmt.Sprintf(`{"name":%q}`, prefix+"category"))
	ingredient := func(suffix string) int64 {
		return create("ingredients", fmt.Sprintf(`{"name":%q,"calories":0.49,"protein":10.12,"fat":5.25,"carbohydrates":20.23}`, prefix+suffix))
	}
	i, j := ingredient("i"), ingredient("j")
	dishBody := func(suffix, extra string) string {
		return fmt.Sprintf(`{"category_id":%d,"name":%q,"portion_weight":2,"price":100%s}`, category, prefix+suffix, extra)
	}
	id = create("dishes", dishBody("dish", ""))
	path := fmt.Sprintf("%s/dishes/%d", base, id)
	patchDish := func(body string, want int) *httptest.ResponseRecorder {
		t.Helper()
		card := request("GET", path, "", 200, true)
		return request("PATCH", path, withDishVersion(t, card, body), want, true)
	}
	public := fmt.Sprintf("/api/v1/public/dishes/%d", id)
	read := func(path string, auth bool) dishResponse {
		t.Helper()
		var d dishResponse
		decode(request("GET", path, "", 200, auth), &d)
		return d
	}
	check := func(n *nutritionResponse, manual bool, want [4]float64) {
		t.Helper()
		if n == nil || n.IsManual != manual {
			t.Fatalf("wrong nutrition mode: %+v", n)
		}
		for index, value := range []*float64{n.Calories, n.Protein, n.Fat, n.Carbohydrates} {
			if value == nil || *value != want[index] {
				t.Fatalf("nutrition value %d: got %+v want %v", index, value, want[index])
			}
		}
	}
	checkBoth := func(manual bool, want [4]float64) {
		t.Helper()
		check(read(path, true).Nutrition, manual, want)
		d := read(public, false)
		check(d.Nutrition, manual, want)
		if d.ManualNutrition != nil {
			t.Fatal("manual settings leaked into public response")
		}
	}
	stored := func(manual, saved bool) {
		t.Helper()
		var mode, hasValues bool
		if err := db.QueryRowContext(ctx, `SELECT is_manual, calories IS NOT NULL AND protein IS NOT NULL AND fat IS NOT NULL AND carbohydrates IS NOT NULL FROM dish_nutrition WHERE dish_id=$1`, id).Scan(&mode, &hasValues); err != nil || mode != manual || hasValues != saved {
			t.Fatalf("settings: %v %v %v", mode, hasValues, err)
		}
	}
	countAudit := func() int {
		t.Helper()
		var count int
		if err := db.GetContext(ctx, &count, `SELECT count(*) FROM audit_log WHERE admin_id=$1`, actor); err != nil {
			t.Fatal(err)
		}
		return count
	}
	t.Log("default mode, creation trigger, empty composition, exact aggregate rounding")
	checkBoth(false, [4]float64{})
	stored(false, false)
	patchDish(fmt.Sprintf(`{"ingredients":[{"ingredient_id":%d,"weight":1},{"ingredient_id":%d,"weight":1}]}`, i, j), 200)
	checkBoth(false, [4]float64{0.01, 0.20, 0.11, 0.40})
	stored(false, false)
	manual := `{"is_manual":true,"calories":250.25,"protein":0,"fat":5.5,"carbohydrates":20}`
	manualValues := [4]float64{250.25, 0, 5.5, 20}
	request("PATCH", path, `{"nutrition":`+manual+`}`, 401, false)
	patchDish(fmt.Sprintf(`{"ingredients":[{"ingredient_id":%d,"weight":2}],"nutrition":%s}`, i, manual), 200)
	checkBoth(true, manualValues)
	combined := read(path, true)
	if combined.Ingredients == nil || len(*combined.Ingredients) != 1 || (*combined.Ingredients)[0].ID != i || (*combined.Ingredients)[0].Weight != 2 {
		t.Fatal("combined composition and manual nutrition update failed")
	}
	stored(true, true)
	currentDishRows := func() string {
		t.Helper()
		var rows string
		if err := db.GetContext(ctx, &rows, `
  SELECT concat_ws('|', d.version, d.ctid, n.ctid, di.ctid)
  FROM dishes d JOIN dish_nutrition n ON n.dish_id = d.id
  JOIN dish_ingredients di ON di.dish_id = d.id WHERE d.id = $1`, id); err != nil {
			t.Fatal(err)
		}
		return rows
	}
	before, beforeRows := countAudit(), currentDishRows()
	patchDish(fmt.Sprintf(`{"price":100,"ingredients":[{"ingredient_id":%d,"weight":2}],"nutrition":%s}`, i, manual), 200)
	patchDish(`{}`, 200)
	if got := countAudit(); got != before {
		t.Fatalf("unchanged dish PATCH created %d audit records", got-before)
	}
	if got := currentDishRows(); got != beforeRows {
		t.Fatalf("unchanged dish PATCH rewrote stored rows: before=%s after=%s", beforeRows, got)
	}
	request("PATCH", fmt.Sprintf("%s/ingredients/%d", base, i), `{"calories":200}`, 200, true)
	patchDish(fmt.Sprintf(`{"ingredients":[{"ingredient_id":%d,"weight":50}]}`, i), 200)
	checkBoth(true, manualValues)
	patchDish(`{"price":125}`, 200)
	checkBoth(true, manualValues)
	t.Log("invalid input must not change dish, composition, settings or audit")
	before = countAudit()
	for _, body := range []string{`null`, `{}`, `{"is_manual":null}`, `{"is_manual":true}`, `{"is_manual":true,"calories":1,"protein":2,"fat":3}`, `{"is_manual":true,"calories":null,"protein":2,"fat":3,"carbohydrates":4}`, `{"is_manual":true,"calories":-1,"protein":2,"fat":3,"carbohydrates":4}`, `{"is_manual":true,"calories":0.001,"protein":2,"fat":3,"carbohydrates":4}`, `{"is_manual":true,"calories":100000000,"protein":2,"fat":3,"carbohydrates":4}`, `{"is_manual":false,"calories":0}`, `{"is_manual":false,"unknown":0}`} {
		patchDish(`{"price":999,"nutrition":`+body+`}`, 400)
	}
	patchDish(fmt.Sprintf(`{"price":999,"ingredients":[{"ingredient_id":%d,"weight":1}],"nutrition":{"is_manual":false}}`, int64(9223372036854775807)), 400)

	price := 999.0
	negative := -1.0
	zero := 0.0
	items := []entity.DishIngredient{{ID: j, Weight: 1}}
	current, err := repo.GetDish(ctx, id)
	if err != nil {
		t.Fatalf("read dish version before rollback test: %v", err)
	}

	_, err = repo.UpdateDish(ctx, actor, id, entity.Dish{
		Version:     current.Version,
		Price:       &price,
		Ingredients: &items,
		Nutrition: &entity.Nutrition{
			IsManual:      true,
			Calories:      &negative,
			Protein:       &zero,
			Fat:           &zero,
			Carbohydrates: &zero,
		},
	})
	var constraintErr *pq.Error
	if !errors.As(err, &constraintErr) || constraintErr.Code != "23514" || constraintErr.Constraint != "dish_nutrition_values_check" {
		t.Fatalf("expected database constraint error: %v", err)
	}
	after, err := repo.GetDish(ctx, id)
	if err != nil {
		t.Fatalf("read dish version after rollback: %v", err)
	}
	if after.Version != current.Version {
		t.Fatalf("rollback changed dish version: before=%d after=%d",
			current.Version, after.Version)
	}
	d := read(path, true)
	if d.Price == nil || *d.Price != 125 || d.Ingredients == nil || len(*d.Ingredients) != 1 || (*d.Ingredients)[0].ID != i || (*d.Ingredients)[0].Weight != 50 || countAudit() != before {
		t.Fatal("failed update was not fully rolled back")
	}
	checkBoth(true, manualValues)
	for _, q := range []string{`UPDATE dish_nutrition SET calories='NaN'::numeric WHERE dish_id=$1`, `UPDATE dish_nutrition SET fat=NULL WHERE dish_id=$1`, `UPDATE dish_nutrition SET protein=-1 WHERE dish_id=$1`} {
		_, err := db.ExecContext(ctx, q, id)
		var pg *pq.Error
		if !errors.As(err, &pg) || pg.Code != "23514" {
			t.Fatalf("database accepted invalid values: %v", err)
		}
	}
	if countAudit() != before {
		t.Fatal("invalid writes changed audit")
	}
	t.Log("switch to automatic and restore saved manual values")
	patchDish(`{"nutrition":{"is_manual":false}}`, 200)
	checkBoth(false, [4]float64{100, 5.06, 2.63, 10.12})
	stored(false, true)
	check(read(path, true).ManualNutrition, true, manualValues)
	patchDish(`{"ingredients":[]}`, 200)
	checkBoth(false, [4]float64{})
	patchDish(`{"nutrition":`+manual+`}`, 200)
	checkBoth(true, manualValues)
	patchDish(`{"nutrition":{"is_manual":false}}`, 200)
	checkBoth(false, [4]float64{})
	manualID := create("dishes", dishBody("manual", `,"nutrition":`+manual))
	check(read(fmt.Sprintf("%s/dishes/%d", base, manualID), true).Nutrition, true, manualValues)
	request("POST", base+"/dishes", dishBody("invalid", `,"nutrition":{"is_manual":true}`), 400, true)
	var count int
	if err := db.GetContext(ctx, &count, `SELECT count(*) FROM dishes WHERE name=$1`, prefix+"invalid"); err != nil || count != 0 {
		t.Fatalf("invalid creation persisted: %v %d", err, count)
	}
	var audited bool
	if err := db.GetContext(ctx, &audited, `SELECT EXISTS(SELECT 1 FROM audit_log WHERE admin_id=$1 AND entity_type='dish_nutrition' AND entity_id=$2 AND operation='UPDATE' AND (old_data->>'is_manual')::boolean=true AND (new_data->>'is_manual')::boolean=false)`, actor, id); err != nil || !audited {
		t.Fatalf("missing nutrition mode audit: %v", err)
	}
	request("POST", base+"/logout", "", 204, true)
	request("PATCH", path, `{"nutrition":{"is_manual":false}}`, 401, true)
}
