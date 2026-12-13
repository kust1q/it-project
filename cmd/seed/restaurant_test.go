package main

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"project/internal/repository/postgres"
	"project/internal/seed"

	"github.com/jmoiron/sqlx"
)

func TestSeedRestaurantValidation(t *testing.T) {
	in := seed.Restaurant()
	if err := seed.ValidateRestaurant(in); err != nil {
		t.Fatal(err)
	}
	in.Contacts[0].Value = " "
	if err := seed.ValidateRestaurant(in); err == nil {
		t.Fatal("accepted empty contact")
	}
	in = seed.Restaurant()
	in.WorkingTime[6].DayOfWeek = 1
	if err := seed.ValidateRestaurant(in); err == nil {
		t.Fatal("accepted duplicate day")
	}
	in = seed.Restaurant()
	in.WorkingTime[0].CloseTime = "08:00"
	if err := seed.ValidateRestaurant(in); err == nil {
		t.Fatal("accepted invalid hours")
	}
}

func TestSeedBaseIntegration(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
	defer cancel()
	control, err := sqlx.ConnectContext(ctx, "postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer control.Close()
	schema := fmt.Sprintf("seed_test_%d", time.Now().UnixNano())
	if _, err := control.ExecContext(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatal(err)
	}
	defer func() {
		cleanup, stop := context.WithTimeout(context.Background(), 15*time.Second)
		defer stop()
		if _, err := control.ExecContext(cleanup, "DROP SCHEMA "+schema+" CASCADE"); err != nil {
			t.Errorf("cleanup: %v", err)
		}
	}()
	var repos [2]*postgres.PostgresRepository
	var pools [2]*sqlx.DB
	for i := range pools {
		target, err := seedTestDSN(dsn, schema)
		if err != nil {
			t.Fatal(err)
		}
		db, err := sqlx.ConnectContext(ctx, "postgres", target)
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		db.SetMaxOpenConns(1)
		var current string
		if err := db.GetContext(ctx, &current, "SELECT current_schema()"); err != nil || current != schema {
			t.Fatalf("wrong schema %q: %v", current, err)
		}
		pools[i] = db
		repos[i] = postgres.NewRepository(db)
	}
	db := pools[0]
	exec := func(query string) {
		t.Helper()
		if _, err := db.ExecContext(ctx, query); err != nil {
			t.Fatal(err)
		}
	}
	files, err := filepath.Glob(filepath.Join("..", "..", "internal", "migrations", "*.up.sql"))
	if err != nil || len(files) == 0 {
		t.Fatalf("migrations: %v", err)
	}
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		exec(string(data))
	}
	baseDate := time.Date(2026, 12, 1, 0, 0, 0, 0, time.FixedZone("MSK", 3*3600))
	views := postgres.SeedViewOptions{Seed: 42, Count: 5000, BatchSize: 1200}
	counts := func(want string) {
		t.Helper()
		var got string
		err := db.GetContext(ctx, &got, `SELECT concat_ws('/',(SELECT count(*) FROM restaurant),
 (SELECT count(*) FROM restaurant_contacts),(SELECT count(*) FROM restaurant_working_time),
 (SELECT count(*) FROM categories),(SELECT count(*) FROM allergens),
 (SELECT count(*) FROM ingredients),(SELECT count(*) FROM ingredient_allergens),
 (SELECT count(*) FROM dishes),(SELECT count(*) FROM dish_ingredients),(SELECT count(*) FROM dish_nutrition),
 (SELECT count(*) FROM promotions),(SELECT count(*) FROM promotion_dishes))`)
		if err != nil || got != want {
			t.Fatalf("counts: got %s, want %s: %v", got, want, err)
		}
	}

	catalog, err := seed.LoadCatalog()
	if err != nil {
		t.Fatal(err)
	}
	in := seed.Restaurant()
	exec("ALTER TABLE restaurant_working_time ADD CONSTRAINT test_fail_day CHECK (day_of_week <> 7)")
	if _, err := repos[0].SeedBase(ctx, in, catalog, baseDate, views); err == nil || !strings.Contains(err.Error(), "schedule row 7") {
		t.Fatalf("expected day 7 failure, got %v", err)
	}
	counts("0/0/0/0/0/0/0/0/0/0/0/0")
	exec("ALTER TABLE restaurant_working_time DROP CONSTRAINT test_fail_day")
	exec("ALTER TABLE ingredient_allergens ADD CONSTRAINT test_fail_link CHECK (false)")
	if _, err := repos[0].SeedBase(ctx, in, catalog, baseDate, views); err == nil || !strings.Contains(err.Error(), "test_fail_link") {
		t.Fatalf("expected rejected link, got %v", err)
	}
	counts("0/0/0/0/0/0/0/0/0/0/0/0")
	exec("ALTER TABLE ingredient_allergens DROP CONSTRAINT test_fail_link")
	exec("ALTER TABLE dish_ingredients ADD CONSTRAINT test_fail_recipe CHECK (false)")
	if _, err := repos[0].SeedBase(ctx, in, catalog, baseDate, views); err == nil || !strings.Contains(err.Error(), "test_fail_recipe") {
		t.Fatalf("expected recipe failure, got %v", err)
	}
	counts("0/0/0/0/0/0/0/0/0/0/0/0")
	var audit int
	if err := db.GetContext(ctx, &audit, "SELECT count(*) FROM audit_log"); err != nil || audit != 0 {
		t.Fatalf("audit after rollback: %d, %v", audit, err)
	}
	exec("ALTER TABLE dish_ingredients DROP CONSTRAINT test_fail_recipe")
	exec("ALTER TABLE promotion_dishes ADD CONSTRAINT test_fail_promo CHECK (false)")
	if _, err := repos[0].SeedBase(ctx, in, catalog, baseDate, views); err == nil || !strings.Contains(err.Error(), "test_fail_promo") {
		t.Fatalf("expected promotion link failure, got %v", err)
	}
	counts("0/0/0/0/0/0/0/0/0/0/0/0")
	if err := db.GetContext(ctx, &audit, "SELECT count(*) FROM audit_log"); err != nil || audit != 0 {
		t.Fatalf("promotion rollback audit: %d, %v", audit, err)
	}
	exec("ALTER TABLE promotion_dishes DROP CONSTRAINT test_fail_promo")
	before := checkViewRollback(t, ctx, db, repos[0], in, catalog, baseDate, views)
	counts("0/0/0/0/0/0/0/0/0/0/0/0")

	for _, repo := range repos {
		if err := repo.CheckSeedTarget(ctx); err != nil {
			t.Fatal(err)
		}
	}
	start := make(chan struct{})
	results := make(chan error, 2)
	for _, repo := range repos {
		go func() {
			<-start
			_, err := repo.SeedBase(ctx, in, catalog, baseDate, views)
			results <- err
		}()
	}
	close(start)
	successes := 0
	for range 2 {
		if err := <-results; err == nil {
			successes++
		} else if !strings.Contains(err.Error(), "restaurant is not empty") {
			t.Errorf("unexpected error: %v", err)
		}
	}
	if successes != 1 {
		t.Fatalf("expected one successful load, got %d", successes)
	}
	counts("1/4/7/12/14/160/86/120/696/120/6/10")
	checkSeedPromotions(t, ctx, db, repos[0], catalog, baseDate)
	checkSeedDishes(t, ctx, db, catalog, baseDate)
	checkSeedViews(t, ctx, db, baseDate, before, views)
	for i, c := range catalog.Categories {
		var position int
		if err := db.GetContext(ctx, &position, "SELECT position FROM categories WHERE name=$1", c.Name); err != nil || position != i+1 {
			t.Fatalf("category %s: position %d, error %v", c.Code, position, err)
		}
	}
	names := map[string]string{}
	for _, a := range catalog.Allergens {
		names[a.Code] = a.Name
	}
	for _, v := range catalog.Ingredients {
		var id int64
		if err := db.GetContext(ctx, &id, `SELECT id FROM ingredients WHERE name=$1 AND calories=$2 AND protein=$3 AND fat=$4 AND carbohydrates=$5`, v.Name, v.Calories, v.Protein, v.Fat, v.Carbohydrates); err != nil {
			t.Fatalf("ingredient %s: %v", v.Code, err)
		}
		for _, code := range v.Allergens {
			var found bool
			if err := db.GetContext(ctx, &found, `SELECT EXISTS(SELECT FROM ingredient_allergens ia JOIN allergens a ON a.id=ia.allergen_id WHERE ia.ingredient_id=$1 AND a.name=$2)`, id, names[code]); err != nil || !found {
				t.Fatalf("link %s/%s: %v", v.Code, code, err)
			}
		}
	}
	got, err := repos[0].GetRestaurant(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != *in.Name || got.Address != *in.Address || len(got.Contacts) != 4 || len(got.WorkingTime) != 7 {
		t.Fatal("incomplete restaurant")
	}
	for i, c := range got.Contacts {
		if c.Type != in.Contacts[i].Type || c.Value != in.Contacts[i].Value {
			t.Fatalf("contact %d", i+1)
		}
	}
	for i, d := range got.WorkingTime {
		want := in.WorkingTime[i]
		if d.DayOfWeek != want.DayOfWeek || (d.OpenTime != want.OpenTime && d.OpenTime != want.OpenTime+":00") || (d.CloseTime != want.CloseTime && d.CloseTime != want.CloseTime+":00") {
			t.Fatalf("day %d: %+v", i+1, d)
		}
	}
}

func seedTestDSN(dsn, schema string) (string, error) {
	if strings.HasPrefix(dsn, "postgres://") || strings.HasPrefix(dsn, "postgresql://") {
		u, err := url.Parse(dsn)
		if err != nil {
			return "", fmt.Errorf("invalid test database URL")
		}
		q := u.Query()
		q.Set("search_path", schema)
		u.RawQuery = q.Encode()
		return u.String(), nil
	}
	return dsn + " search_path=" + schema, nil
}
