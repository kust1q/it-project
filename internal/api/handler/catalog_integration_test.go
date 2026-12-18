package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	"golang.org/x/crypto/bcrypt"

	"project/internal/config"
	"project/internal/domain/entity"
	"project/internal/domain/errs"
	"project/internal/repository/postgres"
	"project/internal/services/allergens"
	"project/internal/services/auth"
	"project/internal/services/catalog"
	"project/internal/services/ingredients"
	"project/internal/services/media"
	"project/internal/services/menu"
)

type catalogTestSessions struct{ sessions map[string]int64 }

func (s *catalogTestSessions) Create(_ context.Context, token string, id int64, _ time.Duration) error {
	s.sessions[token] = id
	return nil
}
func (s *catalogTestSessions) GetAdminID(_ context.Context, token string) (int64, error) {
	id, ok := s.sessions[token]
	if !ok {
		return 0, errs.ErrNotFound
	}
	return id, nil
}
func (s *catalogTestSessions) Delete(_ context.Context, token string) error {
	delete(s.sessions, token)
	return nil
}

type catalogTestPhotoStorage struct {
	media.Storage
	deleted []string
}

func (s *catalogTestPhotoStorage) Delete(_ context.Context, key string) error {
	s.deleted = append(s.deleted, key)
	return nil
}

func withDishVersion(t *testing.T, card *httptest.ResponseRecorder, body string) string {
	t.Helper()

	var dish struct {
		Version int64 `json:"version"`
	}
	if err := json.Unmarshal(card.Body.Bytes(), &dish); err != nil {
		t.Fatalf("decode admin dish: %v", err)
	}
	if dish.Version < 1 {
		t.Fatalf("admin dish returned invalid version: %d", dish.Version)
	}

	var fields map[string]json.RawMessage
	if err := json.Unmarshal([]byte(body), &fields); err != nil || fields == nil {
		t.Fatalf("expected a JSON object for dish PATCH, got %q", body)
	}
	fields["version"] = json.RawMessage(fmt.Sprintf("%d", dish.Version))

	data, err := json.Marshal(fields)
	if err != nil {
		t.Fatalf("encode dish PATCH: %v", err)
	}
	return string(data)
}

func TestCatalogAdminIntegration(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set; use a migrated test database")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	db, err := sqlx.ConnectContext(ctx, "postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	prefix := fmt.Sprintf("test_catalog_%d_", time.Now().UnixNano())
	var dishResult struct{ ID int64 }
	const password = "catalog-test-only-password"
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
		if _, err = tx.ExecContext(cleanup, `DELETE FROM dish_views WHERE dish_id=$1`, dishResult.ID); err != nil {
			t.Errorf("view cleanup: %v", err)
			return
		}
		for _, q := range []string{`DELETE FROM dishes WHERE strpos(name,$1)=1`, `DELETE FROM ingredients WHERE strpos(name,$1)=1`, `DELETE FROM allergens WHERE strpos(name,$1)=1`, `DELETE FROM categories WHERE strpos(name,$1)=1`} {
			if _, err = tx.ExecContext(cleanup, q, prefix); err != nil {
				t.Errorf("cleanup: %v", err)
				return
			}
		}
		if _, err = tx.ExecContext(cleanup, `DELETE FROM audit_log WHERE admin_id=$1`, actor); err != nil {
			t.Errorf("audit cleanup: %v", err)
			return
		}
		if _, err = tx.ExecContext(cleanup, `DELETE FROM admins WHERE id=$1`, actor); err != nil {
			t.Errorf("admin cleanup: %v", err)
			return
		}
		if err = tx.Commit(); err != nil {
			t.Errorf("cleanup commit: %v", err)
		}
	}()
	repo := postgres.NewRepository(db)
	authService := auth.New(repo, &catalogTestSessions{sessions: map[string]int64{}}, time.Hour)
	catalogService := catalog.New(repo)
	photoStorage := &catalogTestPhotoStorage{}
	h := New(Dependencies{
		Menu:        menu.New(repo, slog.Default()),
		Admin:       authService,
		Dishes:      catalogService,
		Categories:  catalogService,
		Allergens:   allergens.New(repo),
		Ingredients: ingredients.New(repo),
		Media:       media.New(repo, photoStorage, slog.Default()),
	}, config.AdminConfig{SessionTTL: time.Hour}, slog.Default())
	router := h.InitRouters()
	const base = "/api/v1/admin"
	var cookie *http.Cookie
	request := func(method, path, body string, want int, authenticated bool) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, path, bytes.NewBufferString(body)).WithContext(ctx)
		req.Header.Set("Content-Type", "application/json")
		if authenticated && cookie != nil {
			req.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		if w.Code != want {
			t.Fatalf("%s %s: got %d want %d: %s", method, path, w.Code, want, w.Body.String())
		}
		return w
	}
	decode := func(w *httptest.ResponseRecorder, dst any) {
		t.Helper()
		if err := json.Unmarshal(w.Body.Bytes(), dst); err != nil {
			t.Fatal(err)
		}
	}
	checkCode := func(w *httptest.ResponseRecorder, code string) {
		t.Helper()
		var got struct {
			Error struct{ Code, Message string } `json:"error"`
		}
		decode(w, &got)
		if got.Error.Code != code || got.Error.Message == "" {
			t.Fatalf("unexpected error: %s", w.Body.String())
		}
	}
	pathID := func(resource string, id int64) string { return fmt.Sprintf("%s/%s/%d", base, resource, id) }
	t.Log("all catalog routes use the actual authorization middleware")
	for _, resource := range []string{"categories", "allergens", "ingredients"} {
		for _, r := range []struct{ method, suffix string }{{"GET", ""}, {"POST", ""}, {"GET", "/1"}, {"PATCH", "/1"}, {"DELETE", "/1"}} {
			request(r.method, base+"/"+resource+r.suffix, `{}`, 401, false)
		}
	}
	request("PATCH", base+"/dishes/1", `{}`, 401, false)
	request("POST", base+"/login", fmt.Sprintf(`{"login":%q,"password":"wrong"}`, prefix+"admin"), 401, false)
	login := fmt.Sprintf(`{"login":%q,"password":%q}`, prefix+"admin", password)
	w := request("POST", base+"/login", login, 204, false)
	for _, c := range w.Result().Cookies() {
		if c.Name == sessionCookie {
			cookie = c
		}
	}
	if cookie == nil || !cookie.HttpOnly {
		t.Fatal("missing session cookie")
	}
	var profile map[string]json.RawMessage
	decode(request("GET", base+"/me", "", 200, true), &profile)
	if len(profile) != 2 || profile["id"] == nil || profile["login"] == nil {
		t.Fatalf("unexpected profile fields: %v", profile)
	}
	var category categoryResponse
	decode(request("POST", base+"/categories", fmt.Sprintf(`{"name":%q}`, prefix+"Category"), 201, true), &category)
	if category.ID <= 0 {
		t.Fatal("missing category ID")
	}
	var categories []categoryResponse
	decode(request("GET", "/api/v1/public/categories", "", 200, false), &categories)
	if !slices.Contains(categories, category) {
		t.Fatalf("category %d missing from public menu", category.ID)
	}
	var publicCategory categoryResponse
	decode(request("GET", fmt.Sprintf("/api/v1/public/categories/%d", category.ID), "", 200, false), &publicCategory)
	if publicCategory != category {
		t.Fatalf("public category = %+v, want %+v", publicCategory, category)
	}

	var secondCategory categoryResponse
	decode(request("POST", base+"/categories", fmt.Sprintf(`{"name":%q}`, prefix+"Other"), 201, true), &secondCategory)
	checkCode(request("PATCH", pathID("categories", category.ID), fmt.Sprintf(`{"name":%q}`, secondCategory.Name), 409, true), "conflict")
	var cp categoryPageResponse
	decode(request("GET", base+"/categories?search="+prefix+"&sort=position&page=1&limit=2", "", 200, true), &cp)
	if len(cp.Items) != 2 || cp.Items[0].ID != category.ID || cp.Items[1].ID != secondCategory.ID {
		t.Fatalf("category tie order: %+v", cp)
	}
	request("GET", base+"/categories/0", "", 400, true)
	request("GET", base+"/categories/abc", "", 400, true)
	decode(request("GET", base+"/categories?search="+prefix+"&page=3&limit=1", "", 200, true), &cp)
	if cp.Items == nil || len(cp.Items) != 0 {
		t.Fatal("expected empty category page")
	}
	createAllergen := func(suffix string) allergenResponse {
		t.Helper()
		var a allergenResponse
		decode(request("POST", base+"/allergens", fmt.Sprintf(`{"name":%q}`, prefix+suffix), 201, true), &a)
		if a.ID <= 0 {
			t.Fatal("missing allergen ID")
		}
		return a
	}
	a := createAllergen("A")
	b := createAllergen("B")
	const absent int64 = 9_223_372_036_854_775_807
	var exists bool
	if err := db.GetContext(ctx, &exists, `SELECT EXISTS(SELECT 1 FROM allergens WHERE id=$1 UNION ALL SELECT 1 FROM ingredients WHERE id=$1)`, absent); err != nil || exists {
		t.Fatalf("missing-ID fixture: %v %v", exists, err)
	}
	createIngredientBody := func(name string, calories float64, links string) string {
		return fmt.Sprintf(`{"name":%q,"calories":%g,"protein":10,"fat":5,"carbohydrates":20%s}`, name, calories, links)
	}
	var i, j ingredientResponse
	decode(request("POST", base+"/ingredients", createIngredientBody("  "+prefix+"I  ", 100, fmt.Sprintf(`,"allergen_ids":[%d,%d]`, a.ID, b.ID)), 201, true), &i)
	decode(request("POST", base+"/ingredients", createIngredientBody(prefix+"J", 50, fmt.Sprintf(`,"allergen_ids":[%d]`, a.ID)), 201, true), &j)
	if i.ID <= 0 || i.Name != prefix+"I" || i.Calories != 100 || i.Protein != 10 || i.Fat != 5 || i.Carbohydrates != 20 || len(i.Allergens) != 2 || j.ID <= 0 {
		t.Fatalf("unexpected ingredients: %+v %+v", i, j)
	}
	ip := pathID("ingredients", i.ID)
	readIngredient := func() ingredientResponse {
		t.Helper()
		var v ingredientResponse
		decode(request("GET", ip, "", 200, true), &v)
		return v
	}
	checkLinks := func(v ingredientResponse, ids ...int64) {
		t.Helper()
		if v.Allergens == nil || len(v.Allergens) != len(ids) {
			t.Fatalf("wrong links: %+v", v.Allergens)
		}
		for k, id := range ids {
			if v.Allergens[k].ID != id {
				t.Fatalf("wrong links: %+v", v.Allergens)
			}
		}
	}
	checkLinks(readIngredient(), a.ID, b.ID)
	checkCode(request("POST", base+"/ingredients", createIngredientBody(i.Name, 100, ""), 409, true), "conflict")
	checkCode(request("PATCH", ip, fmt.Sprintf(`{"name":%q}`, j.Name), 409, true), "conflict")
	for _, body := range []string{`{}`, `{"calories":-1}`, `{"fat":0.001}`, `{"protein":100000000}`, `{"allergen_ids":null}`, `{"name":null}`, `{"allergen_ids":[0]}`, fmt.Sprintf(`{"allergen_ids":[%d,%d]}`, a.ID, a.ID)} {
		request("PATCH", ip, body, 400, true)
	}
	request("POST", base+"/ingredients", `{"name":"missing nutrition"}`, 400, true)
	for _, suffix := range []string{"?sort=bad", "?page=0", "?limit=999999999999999999999", "/0", "/abc"} {
		request("GET", base+"/ingredients"+suffix, "", 400, true)
	}
	maxLimitPath := fmt.Sprintf("%s/ingredients?limit=%d", base, math.MaxInt)
	var maxLimitPage ingredientPageResponse
	decode(request("GET", maxLimitPath, "", 200, true), &maxLimitPage)
	if maxLimitPage.Limit != math.MaxInt {
		t.Fatalf("limit = %d, want %d", maxLimitPage.Limit, math.MaxInt)
	}
	overflowPath := fmt.Sprintf("%s/ingredients?page=%d&limit=2", base, math.MaxInt)
	request("GET", overflowPath, "", 400, true)

	for _, order := range []struct {
		sort string
		ids  []int64
	}{{"", []int64{i.ID, j.ID}}, {"name", []int64{i.ID, j.ID}}, {"-name", []int64{j.ID, i.ID}}, {"calories", []int64{j.ID, i.ID}}, {"-calories", []int64{i.ID, j.ID}}} {
		for index, id := range order.ids {
			var page ingredientPageResponse
			decode(request("GET", fmt.Sprintf("%s/ingredients?search=%s&sort=%s&page=%d&limit=1", base, url.QueryEscape(strings.ToUpper(prefix)), order.sort, index+1), "", 200, true), &page)
			if len(page.Items) != 1 || page.Items[0].ID != id || page.Page != index+1 || page.Limit != 1 {
				t.Fatalf("bad page: %+v", page)
			}
		}
	}
	var page ingredientPageResponse
	decode(request("GET", base+"/ingredients?search="+prefix+"&page=3&limit=1", "", 200, true), &page)
	if page.Items == nil || len(page.Items) != 0 {
		t.Fatal("expected empty ingredient page")
	}
	var noLinks ingredientResponse
	decode(request("POST", base+"/ingredients", createIngredientBody(prefix+"NoLinks", 0, ""), 201, true), &noLinks)
	checkLinks(noLinks)
	if noLinks.Calories != 0 {
		t.Fatal("zero calories not preserved")
	}
	request("DELETE", pathID("ingredients", noLinks.ID), "", 204, true)

	auditCount := func() int {
		t.Helper()
		var n int
		if err := db.GetContext(ctx, &n, `SELECT count(*) FROM audit_log WHERE admin_id=$1`, actor); err != nil {
			t.Fatal(err)
		}
		return n
	}
	count := auditCount()
	checkCode(request("PATCH", ip, fmt.Sprintf(`{"calories":999,"allergen_ids":[%d]}`, absent), 400, true), "invalid_request")
	checkCode(request("POST", base+"/ingredients", createIngredientBody(prefix+"Bad", 123, fmt.Sprintf(`,"allergen_ids":[%d]`, absent)), 400, true), "invalid_request")
	if readIngredient().Calories != 100 || auditCount() != count {
		t.Fatal("failed operation changed ingredient or audit")
	}
	checkLinks(readIngredient(), a.ID, b.ID)
	if err := db.GetContext(ctx, &exists, `SELECT EXISTS(SELECT 1 FROM ingredients WHERE name=$1)`, prefix+"Bad"); err != nil || exists {
		t.Fatalf("failed create was not rolled back: %v %v", exists, err)
	}
	request("PATCH", ip, fmt.Sprintf(`{"name":%q,"calories":120}`, prefix+"RenamedIngredient"), 200, true)
	if readIngredient().Name != prefix+"RenamedIngredient" {
		t.Fatal("ingredient name not updated")
	}
	checkLinks(readIngredient(), a.ID, b.ID)
	t.Log("dish composition, auto nutrition and deduplicated allergens")
	body := fmt.Sprintf(`{"category_id":%d,"name":%q,"portion_weight":200,"price":300,"ingredients":[{"ingredient_id":%d,"weight":100},{"ingredient_id":%d,"weight":100}]}`, category.ID, prefix+"Dish", i.ID, j.ID)
	decode(request("POST", base+"/dishes", body, 201, true), &dishResult)
	dp := pathID("dishes", dishResult.ID)
	patchDish := func(body string, want int) *httptest.ResponseRecorder {
		t.Helper()
		card := request("GET", dp, "", 200, true)
		return request("PATCH", dp, withDishVersion(t, card, body), want, true)
	}
	checkDish := func(path string, auth bool, cal, protein, fat, carbs float64, nIngredients int, ids ...int64) {
		t.Helper()
		var d dishResponse
		decode(request("GET", path, "", 200, auth), &d)
		if d.Ingredients == nil || len(*d.Ingredients) != nIngredients || d.Nutrition == nil || d.Nutrition.IsManual {
			t.Fatalf("bad dish: %+v", d)
		}
		n := d.Nutrition
		for _, p := range []struct {
			v    *float64
			want float64
		}{{n.Calories, cal}, {n.Protein, protein}, {n.Fat, fat}, {n.Carbohydrates, carbs}} {
			if p.v == nil || *p.v != p.want {
				t.Fatalf("bad nutrition: %+v", n)
			}
		}
		if d.Allergens == nil {
			t.Fatal("missing allergens")
		}
		checkLinks(ingredientResponse{Allergens: *d.Allergens}, ids...)
	}
	checkDish(dp, true, 170, 20, 10, 40, 2, a.ID, b.ID)
	publicPath := fmt.Sprintf("/api/v1/public/dishes/%d", dishResult.ID)
	checkDish(publicPath, false, 170, 20, 10, 40, 2, a.ID, b.ID)
	var renamed dishResponse
	decode(request("GET", publicPath, "", 200, false), &renamed)
	foundName := false
	if renamed.Ingredients != nil {
		for _, entry := range *renamed.Ingredients {
			if entry.ID == i.ID && entry.Name == prefix+"RenamedIngredient" {
				foundName = true
			}
		}
	}
	if !foundName {
		t.Fatal("ingredient name not reflected in public dish")
	}
	checkCode(request("DELETE", ip, "", 409, true), "ingredient_in_use")
	checkCode(request("DELETE", pathID("allergens", a.ID), "", 409, true), "allergen_in_use")
	checkCode(request("DELETE", pathID("categories", category.ID), "", 409, true), "category_in_use")
	request("PATCH", ip, fmt.Sprintf(`{"calories":200,"protein":15,"fat":7,"carbohydrates":25,"allergen_ids":[%d]}`, b.ID), 200, true)
	checkLinks(readIngredient(), b.ID)
	checkDish(publicPath, false, 250, 25, 12, 45, 2, a.ID, b.ID)
	request("PATCH", ip, `{"allergen_ids":[]}`, 200, true)
	checkLinks(readIngredient())
	checkDish(publicPath, false, 250, 25, 12, 45, 2, a.ID)
	request("PATCH", pathID("allergens", a.ID), fmt.Sprintf(`{"name":%q}`, prefix+"Renamed"), 200, true)
	var publicDish dishResponse
	publicBody := request("GET", publicPath, "", 200, false)
	var publicFields map[string]json.RawMessage
	decode(publicBody, &publicFields)
	if _, ok := publicFields["version"]; ok {
		t.Fatal("public dish exposes the editing version")
	}
	decode(publicBody, &publicDish)
	if publicDish.Allergens == nil || len(*publicDish.Allergens) != 1 || (*publicDish.Allergens)[0].Name != prefix+"Renamed" {
		t.Fatalf("stale allergen: %v", publicDish.Allergens)
	}
	t.Log("dish PATCH validates the version and rejects stale edits")

	var initial managedDishResponse
	decode(request("GET", dp, "", 200, true), &initial)
	if initial.Version != 1 {
		t.Fatalf("new dish version: got %d, want 1", initial.Version)
	}

	for _, invalidBody := range []string{
		`{"price":350}`,
		`{"version":0,"price":350}`,
		`{"version":-1,"price":350}`,
	} {
		checkCode(request("PATCH", dp, invalidBody, 400, true), "invalid_request")
	}

	checkCode(request("PATCH", pathID("dishes", absent),
		`{"version":1,"price":350}`, 404, true), "not_found")

	// Both edits use the version read before the first save
	firstEdit := fmt.Sprintf(`{"version":%d,"price":350}`, initial.Version)
	staleEdit := fmt.Sprintf(`{"version":%d,"price":999,"ingredients":[]}`, initial.Version)

	request("PATCH", dp, firstEdit, 200, true)
	checkCode(request("PATCH", dp, staleEdit, 409, true), "conflict")

	var saved managedDishResponse
	decode(request("GET", dp, "", 200, true), &saved)
	if saved.Version != initial.Version+1 {
		t.Fatalf("version after one successful edit: got %d, want %d",
			saved.Version, initial.Version+1)
	}
	if saved.Price == nil || *saved.Price != 350 {
		t.Fatalf("stale edit overwrote the price: %+v", saved)
	}
	checkDish(dp, true, 250, 25, 12, 45, 2, a.ID)
	t.Run("lost update without a version check", func(t *testing.T) {
		var demo struct {
			ID int64 `json:"id"`
		}
		createBody := fmt.Sprintf(
			`{"category_id":%d,"name":%q,"portion_weight":100,"price":300}`,
			category.ID, prefix+"LostUpdate",
		)
		decode(request("POST", base+"/dishes", createBody, 201, true), &demo)
		defer request("DELETE", pathID("dishes", demo.ID), "", 204, true)

		// пока обе транзакции открыты, database/sql держит для них
		// два разных подключения к postgres
		first, err := db.BeginTxx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer first.Rollback()

		second, err := db.BeginTxx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer second.Rollback()

		for _, tx := range []*sqlx.Tx{first, second} {
			if _, err := tx.ExecContext(ctx,
				`SELECT set_config('app.current_admin_id', $1, true)`,
				fmt.Sprint(actor),
			); err != nil {
				t.Fatal(err)
			}
		}

		// оба чтения выполняются до первой записи
		const readPrice = `SELECT price FROM dishes WHERE id = $1`
		var firstRead, secondRead float64
		if err := first.GetContext(ctx, &firstRead, readPrice, demo.ID); err != nil {
			t.Fatal(err)
		}
		if err := second.GetContext(ctx, &secondRead, readPrice, demo.ID); err != nil {
			t.Fatal(err)
		}
		if firstRead != 300 || secondRead != 300 {
			t.Fatalf("initial prices: first=%.2f, second=%.2f, want 300 for both",
				firstRead, secondRead)
		}

		const unsafeSave = `UPDATE dishes SET price = $1 WHERE id = $2`

		if _, err := first.ExecContext(ctx, unsafeSave, firstRead+10, demo.ID); err != nil {
			t.Fatal(err)
		}
		if err := first.Commit(); err != nil {
			t.Fatal(err)
		}

		// второй администратор сохраняет результат, вычисленный из старых 300
		if _, err := second.ExecContext(ctx, unsafeSave, secondRead+20, demo.ID); err != nil {
			t.Fatal(err)
		}
		if err := second.Commit(); err != nil {
			t.Fatal(err)
		}

		var finalPrice float64
		if err := db.GetContext(ctx, &finalPrice, readPrice, demo.ID); err != nil {
			t.Fatal(err)
		}
		if finalPrice != 320 {
			t.Fatalf("expected to reproduce lost update: got %.2f, want 320", finalPrice)
		}
		t.Log("both read 300; first saved 310; second saved 320; first increment was lost")
	})
	t.Run("concurrent saves of the same dish version", func(t *testing.T) {
		var demo struct {
			ID int64 `json:"id"`
		}
		createBody := fmt.Sprintf(
			`{"category_id":%d,"name":%q,"portion_weight":100,"price":300}`,
			category.ID, prefix+"VersionConflict",
		)
		decode(request("POST", base+"/dishes", createBody, 201, true), &demo)
		defer request("DELETE", pathID("dishes", demo.ID), "", 204, true)

		var secondActor int64
		err := db.GetContext(ctx, &secondActor, `
			INSERT INTO admins(login, password_hash)
			VALUES ($1, $2)
			RETURNING id`, prefix+"second_admin", string(hash))
		if err != nil {
			t.Fatal(err)
		}
		defer func() {
			if _, err := db.ExecContext(ctx,
				`DELETE FROM audit_log WHERE admin_id = $1`, secondActor); err != nil {
				t.Errorf("clean up second admin audit: %v", err)
				return
			}
			if _, err := db.ExecContext(ctx,
				`DELETE FROM admins WHERE id = $1`, secondActor); err != nil {
				t.Errorf("clean up second admin: %v", err)
			}
		}()

		type edit struct {
			adminID      int64
			price        float64
			ingredientID int64
			weight       float64
		}
		edits := [2]edit{
			{adminID: actor, price: 310, ingredientID: i.ID, weight: 40},
			{adminID: secondActor, price: 320, ingredientID: j.ID, weight: 60},
		}

		var repos [2]*postgres.PostgresRepository
		var versions [2]int64
		var backendPIDs [2]int

		for n := range edits {
			conn, err := sqlx.ConnectContext(ctx, "postgres", dsn)
			if err != nil {
				t.Fatal(err)
			}
			defer conn.Close()
			conn.SetMaxOpenConns(1)
			conn.SetMaxIdleConns(1)

			if err := conn.GetContext(ctx, &backendPIDs[n],
				`SELECT pg_backend_pid()`); err != nil {
				t.Fatal(err)
			}
			repos[n] = postgres.NewRepository(conn)
			dish, err := repos[n].GetDish(ctx, demo.ID)
			if err != nil {
				t.Fatal(err)
			}
			versions[n] = dish.Version
		}

		if backendPIDs[0] == backendPIDs[1] {
			t.Fatalf("expected independent PostgreSQL connections, got PID %d", backendPIDs[0])
		}
		if versions[0] != 1 || versions[1] != 1 {
			t.Fatalf("both admins must read version 1, got %v", versions)
		}

		type result struct {
			editor int
			err    error
		}
		start := make(chan struct{})
		results := make(chan result, len(edits))

		for n := range edits {
			go func(n int) {
				change := edits[n]
				items := []entity.DishIngredient{
					{ID: change.ingredientID, Weight: change.weight},
				}
				<-start
				_, err := repos[n].UpdateDish(ctx, change.adminID, demo.ID, entity.Dish{
					Version:     versions[n],
					Price:       &change.price,
					Ingredients: &items,
				})
				results <- result{editor: n, err: err}
			}(n)
		}
		close(start)

		// джидаемся обоих результатов до проверок и очистки подключений
		var outcomes [2]error
		for range edits {
			r := <-results
			outcomes[r.editor] = r.err
		}

		winner := -1
		switch {
		case outcomes[0] == nil && errors.Is(outcomes[1], errs.ErrConflict):
			winner = 0
		case outcomes[1] == nil && errors.Is(outcomes[0], errs.ErrConflict):
			winner = 1
		default:
			t.Fatalf("expected one success and one conflict, got %v", outcomes)
		}

		var saved managedDishResponse
		decode(request("GET", pathID("dishes", demo.ID), "", 200, true), &saved)
		want := edits[winner]
		if saved.Version != 2 || saved.Price == nil || *saved.Price != want.price {
			t.Fatalf("winner %d: want version 2 and price %.2f, got %+v",
				winner, want.price, saved)
		}
		if saved.Ingredients == nil || len(*saved.Ingredients) != 1 {
			t.Fatalf("expected exactly one ingredient after conflict, got %+v", saved.Ingredients)
		}
		item := (*saved.Ingredients)[0]
		if item.ID != want.ingredientID || item.Weight != want.weight {
			t.Fatalf("winner %d: want ingredient %d at %.2f g, got %+v",
				winner, want.ingredientID, want.weight, item)
		}

		t.Logf("PostgreSQL PIDs %v: admin %d saved version 2; admin %d received conflict",
			backendPIDs, want.adminID, edits[1-winner].adminID)
	})
	patchDish(fmt.Sprintf(`{"ingredients":[{"ingredient_id":%d,"weight":50}]}`, i.ID), 200)
	checkDish(dp, true, 100, 7.5, 3.5, 12.5, 1)
	patchDish(fmt.Sprintf(`{"ingredients":[{"ingredient_id":%d,"weight":50},{"ingredient_id":%d,"weight":100}]}`, i.ID, j.ID), 200)
	checkDish(dp, true, 150, 17.5, 8.5, 32.5, 2, a.ID)
	patchDish(fmt.Sprintf(`{"ingredients":[{"ingredient_id":%d,"weight":50}]}`, i.ID), 200)
	count = auditCount()
	checkCode(patchDish(fmt.Sprintf(`{"price":999,"ingredients":[{"ingredient_id":%d,"weight":1}]}`, absent), 400), "invalid_request")
	for _, body := range []string{`{"ingredients":null}`, fmt.Sprintf(`{"ingredients":[{"ingredient_id":%d,"weight":0}]}`, i.ID), fmt.Sprintf(`{"ingredients":[{"ingredient_id":%d,"weight":0.001}]}`, i.ID), fmt.Sprintf(`{"ingredients":[{"ingredient_id":%d,"weight":1},{"ingredient_id":%d,"weight":2}]}`, i.ID, i.ID)} {
		patchDish(body, 400)
	}
	var price float64
	if err := db.GetContext(ctx, &price, `SELECT price FROM dishes WHERE id=$1`, dishResult.ID); err != nil || price != 350 || auditCount() != count {
		t.Fatalf("dish rollback failed: price=%v err=%v", price, err)
	}
	checkDish(dp, true, 100, 7.5, 3.5, 12.5, 1)
	patchDish(`{"ingredients":[]}`, 200)
	var d dishResponse
	decode(request("GET", dp, "", 200, true), &d)
	if d.Ingredients == nil || len(*d.Ingredients) != 0 {
		t.Fatalf("composition not cleared: %+v", d)
	}
	patchDish(fmt.Sprintf(`{"ingredients":[{"ingredient_id":%d,"weight":10}]}`, i.ID), 200)
	listContainsDish := func(status string, want bool) {
		t.Helper()
		path := fmt.Sprintf("%s/dishes?category_id=%d&search=%s&status=%s", base, category.ID, url.QueryEscape(prefix), status)
		var page managedDishPageResponse
		decode(request("GET", path, "", 200, true), &page)
		if len(page.Items) != 0 && (len(page.Items) != 1 || page.Items[0].ID != dishResult.ID) {
			t.Fatalf("unexpected dishes for status %q: %+v", status, page.Items)
		}
		if (len(page.Items) == 1) != want {
			t.Fatalf("status %q: got %d dishes, want dish present=%v", status, len(page.Items), want)
		}
	}
	listContainsDish("active", true)
	listContainsDish("stopped", false)
	request("PUT", dp+"/stop", `{"enabled":true}`, 204, true)
	listContainsDish("active", false)
	listContainsDish("stopped", true)
	checkCode(request("GET", publicPath, "", 404, false), "not_found")
	request("PUT", dp+"/stop", `{"enabled":false}`, 204, true)
	listContainsDish("active", true)

	var viewsBefore, viewsAfter int
	if err := db.GetContext(ctx, &viewsBefore, `SELECT count(*) FROM dish_views WHERE dish_id=$1`, dishResult.ID); err != nil || viewsBefore == 0 {
		t.Fatalf("missing dish view history: count=%d err=%v", viewsBefore, err)
	}
	request("PUT", dp+"/archive", `{"enabled":true}`, 204, true)
	if err := db.GetContext(ctx, &viewsAfter, `SELECT count(*) FROM dish_views WHERE dish_id=$1`, dishResult.ID); err != nil || viewsAfter != viewsBefore {
		t.Fatalf("archive changed views: before=%d after=%d err=%v", viewsBefore, viewsAfter, err)
	}
	listContainsDish("archived", true)
	listContainsDish("active", false)
	checkCode(request("DELETE", ip, "", 409, true), "ingredient_in_use")
	checkCode(request("DELETE", pathID("categories", category.ID), "", 409, true), "category_in_use")
	patchDish(`{"ingredients":[]}`, 200)
	request("DELETE", ip, "", 204, true)
	request("DELETE", pathID("ingredients", j.ID), "", 204, true)
	checkCode(request("GET", ip, "", 404, true), "not_found")
	checkCode(request("PATCH", ip, `{"fat":0}`, 404, true), "not_found")
	checkCode(request("DELETE", ip, "", 404, true), "not_found")
	request("DELETE", pathID("allergens", a.ID), "", 204, true)
	request("DELETE", pathID("allergens", b.ID), "", 204, true)

	for _, kind := range []string{"allergens", "ingredients", "ingredient_allergens", "dish_ingredients"} {
		var n int
		if err := db.GetContext(ctx, &n, `SELECT count(*) FROM audit_log WHERE admin_id=$1 AND entity_type=$2`, actor, kind); err != nil || n == 0 {
			t.Fatalf("missing audit actor for %s: %v", kind, err)
		}
	}

	var linkAudit bool
	if err := db.GetContext(ctx, &linkAudit, `SELECT EXISTS(SELECT 1 FROM audit_log WHERE admin_id=$1 AND entity_type='ingredient_allergens' AND operation='INSERT' AND (new_data->>'ingredient_id')::bigint=$2 AND (new_data->>'allergen_id')::bigint=$3)`, actor, i.ID, a.ID); err != nil || !linkAudit {
		t.Fatalf("missing link audit: %v", err)
	}
	if err := db.GetContext(ctx, &linkAudit, `SELECT EXISTS(SELECT 1 FROM audit_log WHERE admin_id=$1 AND entity_type='dish_ingredients' AND operation='INSERT' AND (new_data->>'dish_id')::bigint=$2 AND (new_data->>'ingredient_id')::bigint=$3)`, actor, dishResult.ID, i.ID); err != nil || !linkAudit {
		t.Fatalf("missing dish link audit: %v", err)
	}
	var individualPhotoID, dishPhotoID int64
	firstPhotoKey, secondPhotoKey := prefix+"photo-one", prefix+"photo-two"
	for _, photo := range []struct {
		key string
		id  *int64
	}{{firstPhotoKey, &individualPhotoID}, {secondPhotoKey, &dishPhotoID}} {
		if err := db.GetContext(ctx, photo.id, `INSERT INTO dish_photos(dish_id, object_key) VALUES($1, $2) RETURNING id`, dishResult.ID, photo.key); err != nil {
			t.Fatal(err)
		}
	}
	photoPath := fmt.Sprintf("%s/photos/dishes/%d", base, individualPhotoID)
	request("DELETE", photoPath, "", 204, true)
	checkCode(request("DELETE", photoPath, "", 404, true), "not_found")
	var individualPhotoExists bool
	if err := db.GetContext(ctx, &individualPhotoExists, `SELECT EXISTS (SELECT 1 FROM dish_photos WHERE id=$1)`, individualPhotoID); err != nil || individualPhotoExists {
		t.Fatalf("photo metadata was not deleted: exists=%v err=%v", individualPhotoExists, err)
	}

	request("DELETE", dp, "", 204, true)
	checkCode(request("GET", dp, "", 404, true), "not_found")
	var relatedRowsExist bool
	if err := db.GetContext(ctx, &relatedRowsExist, `SELECT EXISTS(SELECT 1 FROM dish_photos WHERE id=$1)
	  OR EXISTS(SELECT 1 FROM dish_ingredients WHERE dish_id=$2)
	  OR EXISTS(SELECT 1 FROM dish_nutrition WHERE dish_id=$2)`, dishPhotoID, dishResult.ID); err != nil || relatedRowsExist {
		t.Fatalf("related dish rows were not deleted: exists=%v err=%v", relatedRowsExist, err)
	}
	if err := db.GetContext(ctx, &viewsAfter, `SELECT count(*) FROM dish_views WHERE dish_id=$1`, dishResult.ID); err != nil || viewsAfter != 0 {
		t.Fatalf("views remain after deletion: count=%d err=%v", viewsAfter, err)
	}
	if !slices.Equal(photoStorage.deleted, []string{firstPhotoKey, secondPhotoKey}) {
		t.Fatalf("deleted storage keys = %v, want both photo keys once", photoStorage.deleted)
	}

	request("POST", base+"/logout", "", 204, true)
	request("GET", base+"/ingredients", "", 401, true)
}
