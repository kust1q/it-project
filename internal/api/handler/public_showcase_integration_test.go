package handler

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jmoiron/sqlx"

	"project/internal/config"
	"project/internal/repository/postgres"
	"project/internal/services/catalog"
	"project/internal/services/dishrules"
	"project/internal/services/media"
	"project/internal/services/menu"
	"project/internal/services/showcase"
)

type showcaseTestPhotoStorage struct {
	media.Storage
}

func (*showcaseTestPhotoStorage) Open(_ context.Context, key string) (io.ReadCloser, string, error) {
	return io.NopCloser(strings.NewReader(key)), "image/png", nil
}

func TestPublicShowcaseIntegration(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	root, err := sqlx.Connect("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	schema := fmt.Sprintf("public_showcase_test_%d", time.Now().UnixNano())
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
	if err != nil || len(files) == 0 {
		t.Fatalf("migrations: %v, %v", files, err)
	}
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(string(data)); err != nil {
			t.Fatalf("%s: %v", file, err)
		}
	}
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := db.Exec(query, args...); err != nil {
			t.Fatal(err)
		}
	}
	number := func(query string, args ...any) int64 {
		t.Helper()
		var n int64
		if err := db.Get(&n, query, args...); err != nil {
			t.Fatal(err)
		}
		return n
	}
	actor := number(`INSERT INTO admins(login,password_hash) VALUES ('admin','unused') RETURNING id`)
	category := number(`INSERT INTO categories(name) VALUES ('Menu') RETURNING id`)
	other := number(`INSERT INTO categories(name) VALUES ('Other') RETURNING id`)
	restaurant := number(`INSERT INTO restaurant(name,description,address) VALUES ('Restaurant','Description','Address') RETURNING id`)
	exec(`INSERT INTO restaurant_contacts(restaurant_id,type,value) VALUES ($1,'phone','123')`, restaurant)
	exec(`INSERT INTO restaurant_working_time(restaurant_id,day_of_week,open_time,close_time) VALUES ($1,1,'10:00','22:00')`, restaurant)
	restaurantPhoto := number(`INSERT INTO restaurant_photos(restaurant_id,object_key) VALUES ($1,'restaurant-photo') RETURNING id`, restaurant)
	now := time.Now().UTC().Truncate(time.Microsecond)
	createDish := func(name string, cat int64, created time.Time, signature, stop, archived bool) int64 {
		t.Helper()
		var signatureSince, stoppedUntil *time.Time
		if signature {
			signatureSince = &created
		}
		if stop {
			until := now.Add(24 * time.Hour)
			stoppedUntil = &until
		}
		return number(`INSERT INTO dishes(category_id,name,description,portion_weight,price,created_at,signature_since,stopped_until,is_archived)
  VALUES ($1,$2,'Details',150,100,$3,$4,$5,$6) RETURNING id`, cat, name, created, signatureSince, stoppedUntil, archived)
	}
	first := createDish("Alpha", category, now.Add(-24*time.Hour), true, false, false)
	signature := createDish("Beta", category, now.AddDate(0, -4, 0), true, false, false)
	newest := createDish("Gamma", category, now.Add(-time.Hour), false, false, false)
	recent := createDish("Delta", category, now.Add(-48*time.Hour), false, false, false)
	old := createDish("Old", other, now.AddDate(0, -4, 0), false, false, false)
	stopped := createDish("Stopped", category, now, true, true, false)
	archived := createDish("Archived", category, now, true, false, true)
	expired := createDish("Expired stop", other, now.AddDate(0, -4, 0), false, false, false)
	exec(`UPDATE dishes SET stopped_until=$2 WHERE id=$1`, expired, now.Add(-time.Second))
	ingredient1 := number(`INSERT INTO ingredients(name,calories,protein,fat,carbohydrates) VALUES ('A',200,10,5,20) RETURNING id`)
	ingredient2 := number(`INSERT INTO ingredients(name,calories,protein,fat,carbohydrates) VALUES ('B',100,4,2,10) RETURNING id`)
	allergen := number(`INSERT INTO allergens(name) VALUES ('Milk') RETURNING id`)
	exec(`INSERT INTO ingredient_allergens(ingredient_id,allergen_id) VALUES ($1,$3),($2,$3)`, ingredient1, ingredient2, allergen)
	exec(`INSERT INTO dish_ingredients(dish_id,ingredient_id,weight) VALUES ($1,$2,100),($1,$3,50)`, first, ingredient1, ingredient2)
	exec(`UPDATE dish_nutrition SET is_manual=false,calories=999,protein=99,fat=99,carbohydrates=99 WHERE dish_id=$1`, first)
	exec(`UPDATE dish_nutrition SET is_manual=true,calories=321,protein=12,fat=13,carbohydrates=14 WHERE dish_id=$1`, newest)
	photo := func(id int64, key string, pos int, primary bool) int64 {
		return number(`INSERT INTO dish_photos(dish_id,object_key,position,is_primary) VALUES ($1,$2,$3,$4) RETURNING id`, id, key, pos, primary)
	}
	secondaryPhoto := photo(first, "secondary", 2, false)
	mainPhoto := photo(first, "primary", 0, true)
	stoppedPhoto := photo(stopped, "stopped", 0, true)
	archivedPhoto := photo(archived, "archived", 0, true)
	promotion := func(name string, discount int, from, until time.Time, enabled, all bool) int64 {
		return number(`INSERT INTO promotions(name,discount_percent,starts_at,ends_at,is_enabled,applies_to_all) VALUES ($1,$2,$3,$4,$5,$6) RETURNING id`, name, discount, from, until, enabled, all)
	}
	from, until := now.Add(-24*time.Hour), now.Add(24*time.Hour)
	all := promotion("All", 10, from, until, true, true)
	selected := promotion("Selected", 20, from, until, true, false)
	exec(`INSERT INTO promotion_dishes(promotion_id,dish_id) VALUES ($1,$2)`, selected, first)
	promotion("Disabled", 50, from, until, false, true)
	promotion("Future", 50, until, until.Add(time.Hour), true, true)
	promotion("Past", 50, from.Add(-time.Hour), from, true, true)

	gin.SetMode(gin.TestMode)
	repo := postgres.NewRepository(db)
	logger := slog.Default()
	catalogService := catalog.New(repo)
	router := New(Dependencies{Admin: catalogTestAdmin{id: actor}, Dishes: catalogService, Categories: catalogService, Menu: menu.New(repo, logger), Showcase: showcase.New(repo), Media: media.New(repo, &showcaseTestPhotoStorage{}, logger)}, config.AdminConfig{}, logger).InitRouters()
	serve := func(method, path, body string, admin bool) *httptest.ResponseRecorder {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		req := httptest.NewRequest(method, path, strings.NewReader(body)).WithContext(ctx)
		req.Header.Set("Content-Type", "application/json")
		if admin {
			req.AddCookie(&http.Cookie{Name: sessionCookie, Value: "test-session"})
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		return w
	}
	request := func(method, path, body string, admin bool, want int) *httptest.ResponseRecorder {
		t.Helper()
		w := serve(method, path, body, admin)
		if w.Code != want {
			t.Fatalf("%s %s: got %d want %d: %s", method, path, w.Code, want, w.Body.String())
		}
		return w
	}
	get := func(path string, value any) {
		t.Helper()
		if err := json.Unmarshal(request("GET", path, "", false, 200).Body.Bytes(), value); err != nil {
			t.Fatal(err)
		}
	}
	ids := func(dishes []dishResponse) []int64 {
		out := make([]int64, 0, len(dishes))
		for _, d := range dishes {
			out = append(out, d.ID)
		}
		return out
	}
	assertIDs := func(label string, dishes []dishResponse, want ...int64) {
		t.Helper()
		if !slices.Equal(ids(dishes), want) {
			t.Fatalf("%s: got %v want %v", label, ids(dishes), want)
		}
	}
	dishPath := func(id int64) string { return fmt.Sprintf("/api/v1/public/dishes/%d", id) }
	adminPath := func(id int64) string { return fmt.Sprintf("/api/v1/admin/dishes/%d", id) }
	viewCount := func() int64 { return number(`SELECT count(*) FROM dish_views`) }
	checkPublic := func(d dishResponse) {
		t.Helper()
		if d.IsArchived != nil || d.StoppedUntil != nil || d.CreatedAt != nil || d.SignatureSince != nil || d.ManualNutrition != nil {
			t.Fatalf("admin fields in public response: %+v", d)
		}
	}
	checkDetails := func(d dishResponse) {
		t.Helper()
		checkPublic(d)
		if d.ID != first || d.Name == nil || *d.Name != "Alpha" || d.Description == nil || *d.Description != "Details" || d.PortionWeight == nil || *d.PortionWeight != 150 || d.Price == nil || *d.Price != 100 || d.FinalPrice != 72 {
			t.Fatalf("unexpected dish: %+v", d)
		}
		if d.Ingredients == nil || !slices.Equal(*d.Ingredients, []dishIngredientResponse{{ID: ingredient1, Name: "A", Weight: 100}, {ID: ingredient2, Name: "B", Weight: 50}}) || d.Allergens == nil || !slices.Equal(*d.Allergens, []allergenResponse{{ID: allergen, Name: "Milk"}}) {
			t.Fatalf("composition or allergens: %+v", d)
		}
		n := d.Nutrition
		if n == nil || n.IsManual || n.Calories == nil || *n.Calories != 250 || n.Protein == nil || *n.Protein != 12 || n.Fat == nil || *n.Fat != 6 || n.Carbohydrates == nil || *n.Carbohydrates != 25 {
			t.Fatalf("auto nutrition: %+v", n)
		}
		if len(d.Promotions) != 2 || d.Promotions[0].ID != all || d.Promotions[1].ID != selected {
			t.Fatalf("active promotions: %+v", d.Promotions)
		}
		if len(d.Photos) != 2 || d.Photos[0].ID != mainPhoto || !d.Photos[0].IsPrimary || d.Photos[0].Position != 0 || d.Photos[0].URL != fmt.Sprintf("/api/v1/public/photos/dishes/%d", mainPhoto) || d.Photos[1].ID != secondaryPhoto || d.Photos[1].IsPrimary {
			t.Fatalf("photos: %+v", d.Photos)
		}
	}
	checkHome := func(h homeResponse) {
		t.Helper()
		if h.Restaurant.ID != restaurant || len(h.Restaurant.Contacts) != 1 || len(h.Restaurant.WorkingTime) != 1 || len(h.Restaurant.Photos) != 1 || h.Restaurant.Photos[0].ID != restaurantPhoto {
			t.Fatalf("restaurant: %+v", h.Restaurant)
		}
		seen := map[int64]bool{}
		items := append(slices.Clone(h.SignatureDishes), h.NewDishes...)
		if h.DishOfDay != nil {
			items = append(items, *h.DishOfDay)
		}
		for _, d := range items {
			checkPublic(d)
			if seen[d.ID] || d.ID == stopped || d.ID == archived {
				t.Fatalf("duplicate or hidden home dish: %d", d.ID)
			}
			seen[d.ID] = true
		}
	}
	home := func() homeResponse {
		t.Helper()
		var h homeResponse
		get("/api/v1/public/home", &h)
		checkHome(h)
		return h
	}
	t.Log("public menu, filters, pagination, photos and administrative reads")
	var categories []categoryResponse
	get("/api/v1/public/categories", &categories)
	if len(categories) != 2 || categories[0].ID != category || categories[1].ID != other {
		t.Fatalf("categories: %+v", categories)
	}
	get("/api/v1/public/categories?search=me&sort=-name&limit=1", &categories)
	if len(categories) != 1 || categories[0].ID != category {
		t.Fatalf("filtered categories: %+v", categories)
	}
	get("/api/v1/public/categories?sort=-name&page=2&limit=1", &categories)
	if len(categories) != 1 || categories[0].ID != category {
		t.Fatalf("second category page: %+v", categories)
	}
	get("/api/v1/public/categories?page=3&limit=1", &categories)
	if categories == nil || len(categories) != 0 {
		t.Fatalf("empty category page: %+v", categories)
	}
	request("GET", "/api/v1/public/categories?sort=bad", "", false, 400)
	request("GET", "/api/v1/public/categories?page=0", "", false, 400)
	var cat categoryResponse
	get(fmt.Sprintf("/api/v1/public/categories/%d", category), &cat)
	if cat.ID != category {
		t.Fatalf("category: %+v", cat)
	}
	var page dishPageResponse
	get(fmt.Sprintf("/api/v1/public/dishes?category_id=%d&sort=price&limit=2", category), &page)
	assertIDs("first page", page.Items, first, signature)
	if page.Page != 1 || page.Limit != 2 || page.Items[0].FinalPrice != 72 || len(page.Items[0].Photos) != 2 {
		t.Fatalf("page: %+v", page)
	}
	get(fmt.Sprintf("/api/v1/public/dishes?category_id=%d&sort=price&limit=2&page=2", category), &page)
	assertIDs("second page", page.Items, newest, recent)
	get("/api/v1/public/dishes?sort=name&limit=20", &page)
	assertIDs("all visible", page.Items, first, signature, recent, expired, newest, old)
	for _, d := range page.Items {
		checkPublic(d)
	}
	get("/api/v1/public/dishes?search=ALPH", &page)
	assertIDs("search", page.Items, first)
	for _, id := range []int64{stopped, archived} {
		request("GET", dishPath(id), "", false, 404)
		request("GET", adminPath(id), "", true, 200)
	}
	for _, id := range []int64{stoppedPhoto, archivedPhoto} {
		request("GET", photoURL("dishes", id), "", false, 404)
		request("GET", fmt.Sprintf("/api/v1/admin/photos/dishes/%d", id), "", true, 200)
	}
	w := request("GET", photoURL("dishes", mainPhoto), "", false, 200)
	if w.Body.String() != "primary" || w.Header().Get("Content-Type") != "image/png" {
		t.Fatalf("photo response: %s", w.Body.String())
	}
	request("GET", photoURL("restaurant", restaurantPhoto), "", false, 200)
	request("GET", adminPath(first), "", true, 200)
	h := home()
	if h.DishOfDay != nil {
		t.Fatal("dish of day without views")
	}
	assertIDs("signature", h.SignatureDishes, signature, first)
	assertIDs("new", h.NewDishes, newest, recent)
	if viewCount() != 0 {
		t.Fatal("list, home, photos or admin detail recorded a view")
	}
	var detail dishResponse
	get(dishPath(first), &detail)
	checkDetails(detail)
	get(dishPath(newest), &detail)
	n := detail.Nutrition
	if n == nil || !n.IsManual || n.Calories == nil || *n.Calories != 321 || n.Protein == nil || *n.Protein != 12 || n.Fat == nil || *n.Fat != 13 || n.Carbohydrates == nil || *n.Carbohydrates != 14 {
		t.Fatalf("manual nutrition: %+v", n)
	}
	checkPublic(detail)
	get(dishPath(expired), &detail)
	if viewCount() != 3 {
		t.Fatalf("visitor views=%d, want 3", viewCount())
	}
	if home().DishOfDay != nil {
		t.Fatal("selected before first hour")
	}

	t.Log("selected dish details, stop, archive and immediate visibility")
	for _, id := range []int64{first, newest} {
		exec(`INSERT INTO dish_of_day(dish_id,selected_at) VALUES ($1,now()) ON CONFLICT(id) DO UPDATE SET dish_id=EXCLUDED.dish_id,selected_at=EXCLUDED.selected_at`, id)
		h = home()
		if h.DishOfDay == nil || h.DishOfDay.ID != id {
			t.Fatalf("selected dish %d not returned: %+v", id, h.DishOfDay)
		}
		if id == first {
			checkDetails(*h.DishOfDay)
			assertIDs("signature without selected", h.SignatureDishes, signature)
		} else {
			assertIDs("new without selected", h.NewDishes, recent)
		}
	}
	for _, state := range []string{"stop", "archive"} {
		exec(`INSERT INTO dish_of_day(dish_id,selected_at) VALUES ($1,now()) ON CONFLICT(id) DO UPDATE SET dish_id=EXCLUDED.dish_id,selected_at=EXCLUDED.selected_at`, first)
		request("PUT", adminPath(first)+"/"+state, `{"enabled":true}`, true, 204)
		request("GET", dishPath(first), "", false, 404)
		request("GET", photoURL("dishes", mainPhoto), "", false, 404)
		get("/api/v1/public/dishes?search=Alpha", &page)
		assertIDs("hidden list", page.Items)
		h = home()
		if h.DishOfDay != nil || number(`SELECT count(*) FROM dish_of_day`) != 0 {
			t.Fatalf("hidden selection still present: %+v", h.DishOfDay)
		}
		assertIDs("hidden signature", h.SignatureDishes, signature)
		request("GET", adminPath(first), "", true, 200)
		request("PUT", adminPath(first)+"/"+state, `{"enabled":false}`, true, 204)
		get("/api/v1/public/dishes?search=Alpha", &page)
		assertIDs("restored list", page.Items, first)
	}
	if viewCount() != 3 {
		t.Fatalf("non-visitor reads recorded views: %d", viewCount())
	}

	t.Log("statistics use Moscow day bounds and last event, not greatest id")
	exec(`DELETE FROM dish_views`)
	fixed := time.Date(2026, 12, 6, 21, 0, 0, 0, time.UTC)
	insertView := func(id int64, at time.Time) int64 {
		return number(`INSERT INTO dish_views(dish_id,viewed_at) VALUES ($1,$2) RETURNING id`, id, at)
	}
	insertView(first, fixed.Add(-time.Microsecond))
	insertView(first, fixed)
	insertView(first, fixed.Add(time.Minute))
	lastID := insertView(first, fixed.Add(time.Minute))
	insertView(first, fixed.Add(30*time.Second))
	insertView(first, fixed.Add(time.Hour+time.Microsecond))
	stats, err := repo.ListDishViewStats(t.Context(), fixed, fixed.Add(time.Hour))
	if err != nil || len(stats) != 1 || stats[0].DishID != first || stats[0].Count != 4 || stats[0].LastID != lastID || !stats[0].FirstView.Equal(fixed) || !stats[0].LastView.Equal(fixed.Add(time.Minute)) {
		t.Fatalf("statistics: %+v, err=%v", stats, err)
	}
	exec(`DELETE FROM dish_views`)
	exec(`DELETE FROM dish_of_day`)
	insertView(stopped, time.Now())
	insertView(archived, time.Now())
	if h := home(); h.DishOfDay != nil || number(`SELECT count(*) FROM dish_of_day`) != 0 {
		t.Fatalf("selection with only hidden views: %+v", h.DishOfDay)
	}
	exec(`DELETE FROM dish_views`)

	t.Log("concurrent home requests and visitor view writes")
	start := dishrules.MoscowDay(time.Now())
	ready := time.Since(start) >= time.Hour+time.Second
	if ready {
		insertView(first, start)
		insertView(first, start.Add(time.Second))
	}
	before := viewCount()
	const parallel = 12
	type result struct {
		path string
		w    *httptest.ResponseRecorder
	}
	results := make(chan result, parallel*2)
	gate := make(chan struct{})
	var wg sync.WaitGroup
	for i := 0; i < parallel; i++ {
		for _, path := range []string{"/api/v1/public/home", dishPath(first)} {
			wg.Add(1)
			go func(path string) { defer wg.Done(); <-gate; results <- result{path, serve("GET", path, "", false)} }(path)
		}
	}
	close(gate)
	wg.Wait()
	close(results)
	for r := range results {
		if r.w.Code != 200 {
			t.Fatalf("concurrent %s: %d %s", r.path, r.w.Code, r.w.Body.String())
		}
		if r.path == "/api/v1/public/home" {
			var h homeResponse
			if err := json.Unmarshal(r.w.Body.Bytes(), &h); err != nil || h.DishOfDay != nil && h.DishOfDay.ID != first {
				t.Fatalf("concurrent home: %s, err=%v", r.w.Body.String(), err)
			}
			checkHome(h)
		}
	}
	if got := viewCount(); got != before+parallel {
		t.Fatalf("concurrent views=%d want %d", got, before+parallel)
	}
	h = home()
	if ready && start.Equal(dishrules.MoscowDay(time.Now())) {
		if h.DishOfDay == nil || h.DishOfDay.ID != first || number(`SELECT count(*) FROM dish_of_day`) != 1 {
			t.Fatalf("concurrent selection: %+v", h.DishOfDay)
		}
		checkDetails(*h.DishOfDay)
	} else if h.DishOfDay != nil {
		t.Fatalf("premature selection: %+v", h.DishOfDay)
	}
}
