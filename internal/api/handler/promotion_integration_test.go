package handler

import (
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
	"project/internal/repository/postgres"
	"project/internal/services/catalog"
	"project/internal/services/media"
	"project/internal/services/menu"
	"project/internal/services/promotions"
	"slices"
)

func TestPromotionAdminIntegration(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	root, err := sqlx.Connect("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	schema := fmt.Sprintf("promotion_test_%d", time.Now().UnixNano())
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

	var actor, category int64
	if err := db.Get(&actor, `INSERT INTO admins(login,password_hash) VALUES('admin','unused') RETURNING id`); err != nil {
		t.Fatal(err)
	}
	if err := db.Get(&category, `INSERT INTO categories(name) VALUES('Menu') RETURNING id`); err != nil {
		t.Fatal(err)
	}
	gin.SetMode(gin.TestMode)
	repo := postgres.NewRepository(db)
	router := New(Dependencies{Admin: catalogTestAdmin{id: actor}, Promotions: promotions.New(repo), Dishes: catalog.New(repo), Menu: menu.New(repo, slog.Default()), Media: media.New(repo, &catalogTestPhotoStorage{}, slog.Default())}, config.AdminConfig{}, slog.Default()).InitRouters()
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
			t.Fatalf("%s %s got %d want %d: %s", method, path, w.Code, want, w.Body.String())
		}
		return w
	}
	decode := func(w *httptest.ResponseRecorder, v any) {
		t.Helper()
		if err := json.Unmarshal(w.Body.Bytes(), v); err != nil {
			t.Fatal(err)
		}
	}
	const base = "/api/v1/admin/promotions"
	const adminDishes = "/api/v1/admin/dishes"
	path := func(id int64) string { return fmt.Sprintf("%s/%d", base, id) }
	createDish := func(name string) int64 {
		t.Helper()
		var v struct {
			ID int64 `json:"id"`
		}
		decode(request("POST", adminDishes, fmt.Sprintf(`{"category_id":%d,"name":%q,"portion_weight":100,"price":100}`, category, name), true, 201), &v)
		return v.ID
	}
	d1, d2 := createDish("First"), createDish("Second")
	now := time.Now().UTC().Truncate(time.Second)
	body := func(name string, percent float64, enabled, all bool, ids []int64, from, until time.Time) string {
		t.Helper()
		data, err := json.Marshal(promotionRequest{Name: name, DiscountPercent: percent, IsEnabled: &enabled, AppliesToAll: &all, DishIDs: ids, StartsAt: from, EndsAt: until})
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	active := func(name string, percent float64, enabled, all bool, ids []int64) string {
		return body(name, percent, enabled, all, ids, now.Add(-time.Hour), now.Add(time.Hour))
	}
	create := func(data string) managedPromotionResponse {
		t.Helper()
		var p managedPromotionResponse
		decode(request("POST", base, data, true, 201), &p)
		if p.ID <= 0 {
			t.Fatal("missing ID")
		}
		return p
	}
	get := func(id int64) managedPromotionResponse {
		t.Helper()
		var p managedPromotionResponse
		decode(request("GET", path(id), "", true, 200), &p)
		return p
	}
	update := func(id int64, data string, want int) { t.Helper(); request("PUT", path(id), data, true, want) }
	checkPrice := func(id int64, price float64, promos ...int64) {
		t.Helper()
		var d dishResponse
		decode(request("GET", fmt.Sprintf("/api/v1/public/dishes/%d", id), "", false, 200), &d)
		ids := make([]int64, 0, len(d.Promotions))
		for _, p := range d.Promotions {
			ids = append(ids, p.ID)
		}
		if d.FinalPrice != price || !slices.Equal(ids, promos) {
			t.Fatalf("dish %d price=%v promotions=%v; want %v %v", id, d.FinalPrice, ids, price, promos)
		}
	}
	for _, r := range []struct{ method, path string }{{"GET", base}, {"GET", path(1)}, {"POST", base}, {"PUT", path(1)}, {"DELETE", path(1)}} {
		request(r.method, r.path, `{}`, false, 401)
	}
	request("POST", base, `{}`, true, 400)
	request("POST", base, active("Bad", 100, true, true, nil), true, 400)
	request("POST", base, active("Bad", 10, true, false, []int64{d1, d1}), true, 400)
	request("POST", base, active("Bad", 10, true, true, []int64{d1}), true, 400)
	request("POST", base, active("Bad", 10, true, false, nil), true, 400)
	request("GET", base+"?sort=bad", "", true, 400)
	request("GET", base+"?page=0", "", true, 400)
	p := create(active("Selected", 20, true, false, []int64{d1}))
	if p.AppliesToAll || !p.IsEnabled || !slices.Equal(p.DishIDs, []int64{d1}) || p.DiscountPercent != 20 {
		t.Fatalf("created %+v", p)
	}
	checkPrice(d1, 80, p.ID)
	checkPrice(d2, 100)
	all := create(active("All", 10, true, true, nil))
	if !all.AppliesToAll || all.DishIDs == nil || len(all.DishIDs) != 0 {
		t.Fatalf("all %+v", all)
	}
	checkPrice(d1, 72, p.ID, all.ID)
	checkPrice(d2, 90, all.ID)
	d3 := createDish("Later")
	checkPrice(d3, 90, all.ID)
	disabled := create(active("Disabled", 50, false, true, nil))
	future := create(body("Future", 50, true, true, nil, now.Add(time.Hour), now.Add(2*time.Hour)))
	expired := create(body("Expired", 50, true, true, nil, now.Add(-2*time.Hour), now.Add(-time.Hour)))
	checkPrice(d1, 72, p.ID, all.ID)
	var list promotionPageResponse
	decode(request("GET", base+"?search=select&sort=name&page=1&limit=1", "", true, 200), &list)
	if list.Page != 1 || list.Limit != 1 || len(list.Items) != 1 || list.Items[0].ID != p.ID {
		t.Fatalf("list %+v", list)
	}
	decode(request("GET", base+"?sort=discount_percent&limit=1", "", true, 200), &list)
	if len(list.Items) != 1 || list.Items[0].ID != all.ID {
		t.Fatalf("sorted %+v", list)
	}
	decode(request("GET", base+"?search=select&page=2&limit=1", "", true, 200), &list)
	if list.Items == nil || len(list.Items) != 0 {
		t.Fatalf("empty %+v", list)
	}
	update(p.ID, active("Selected", 25, true, false, []int64{d2}), 200)
	checkPrice(d1, 90, all.ID)
	checkPrice(d2, 67.5, p.ID, all.ID)
	update(p.ID, active("Selected", 25, true, true, nil), 200)
	if got := get(p.ID); !got.AppliesToAll || got.DishIDs == nil || len(got.DishIDs) != 0 {
		t.Fatalf("switched all %+v", got)
	}
	checkPrice(d3, 67.5, p.ID, all.ID)
	update(p.ID, active("Selected", 25, true, false, []int64{d2}), 200)
	auditCount := func() int {
		t.Helper()
		var n int
		if err := db.Get(&n, `SELECT count(*) FROM audit_log WHERE entity_type IN ('promotions','promotion_dishes')`); err != nil {
			t.Fatal(err)
		}
		return n
	}
	count := auditCount()
	update(p.ID, active("Rollback", 40, true, false, []int64{d1, 999999999}), 400)
	got := get(p.ID)
	if got.Name != "Selected" || got.DiscountPercent != 25 || got.AppliesToAll || !slices.Equal(got.DishIDs, []int64{d2}) || auditCount() != count {
		t.Fatalf("rollback %+v", got)
	}
	request("POST", base, active("Rollback create", 20, true, false, []int64{999999999}), true, 400)
	var failed int
	if err := db.Get(&failed, `SELECT count(*) FROM promotions WHERE name='Rollback create'`); err != nil || failed != 0 || auditCount() != count {
		t.Fatalf("create rollback count=%d err=%v", failed, err)
	}
	checkPrice(d2, 67.5, p.ID, all.ID)
	dishPath := fmt.Sprintf("%s/%d", adminDishes, d2)
	card := request("GET", dishPath, "", true, 200)
	request("PATCH", dishPath, withDishVersion(t, card, `{"price":200}`), true, 200)
	checkPrice(d2, 135, p.ID, all.ID)
	var menuPage struct {
		Items []dishResponse `json:"items"`
	}
	decode(request("GET", "/api/v1/public/dishes?sort=price&limit=10", "", false, 200), &menuPage)
	if len(menuPage.Items) != 3 || menuPage.Items[0].FinalPrice != 90 || menuPage.Items[2].FinalPrice != 135 {
		t.Fatalf("menu order %+v", menuPage)
	}
	onlyFirst := create(active("Only first", 10, true, false, []int64{d1}))
	both := create(active("Both", 10, true, false, []int64{d1, d3}))
	request("DELETE", fmt.Sprintf("%s/%d", adminDishes, d1), "", true, 204)
	if got := get(onlyFirst.ID); got.IsEnabled || len(got.DishIDs) != 0 {
		t.Fatalf("promotion without dishes remains active: %+v", got)
	}
	if got := get(both.ID); !got.IsEnabled || !slices.Equal(got.DishIDs, []int64{d3}) {
		t.Fatalf("promotion with a remaining dish changed incorrectly: %+v", got)
	}
	if got := get(all.ID); !got.IsEnabled || !got.AppliesToAll {
		t.Fatalf("global promotion changed: %+v", got)
	}
	update(p.ID, active("Selected", 25, false, false, []int64{d2}), 200)
	checkPrice(d2, 180, all.ID)
	for _, id := range []int64{p.ID, all.ID, disabled.ID, future.ID, expired.ID, onlyFirst.ID, both.ID} {
		request("DELETE", path(id), "", true, 204)
		request("GET", path(id), "", true, 404)
	}
	request("DELETE", path(p.ID), "", true, 404)
	update(p.ID, active("Missing", 10, true, true, nil), 404)
	checkPrice(d2, 200)
	var links int
	if err := db.Get(&links, `SELECT count(*) FROM promotion_dishes`); err != nil || links != 0 {
		t.Fatalf("links=%d err=%v", links, err)
	}
	var audited int
	if err := db.Get(&audited, `SELECT count(*) FROM audit_log WHERE admin_id=$1 AND entity_type='promotion_dishes' AND COALESCE(new_data,old_data)->>'promotion_id'=$2 AND COALESCE(new_data,old_data)->>'dish_id'=$3`, actor, fmt.Sprint(p.ID), fmt.Sprint(d2)); err != nil || audited < 2 {
		t.Fatalf("link audit=%d err=%v", audited, err)
	}
	var priceAudit int
	if err := db.Get(&priceAudit, `SELECT count(*) FROM audit_log WHERE admin_id=$1 AND entity_type='dishes' AND entity_id=$2 AND operation='UPDATE' AND (new_data->>'price')::numeric=200 AND (old_data->>'price')::numeric=100`, actor, d2); err != nil || priceAudit != 1 {
		t.Fatalf("price audit=%d err=%v", priceAudit, err)
	}
	var badActor int
	if err := db.Get(&badActor, `SELECT count(*) FROM audit_log WHERE entity_type IN ('promotions','promotion_dishes') AND admin_id IS DISTINCT FROM $1`, actor); err != nil || badActor != 0 {
		t.Fatalf("audit actor count=%d err=%v", badActor, err)
	}
}
