package migrations_test

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	_ "github.com/lib/pq"
)

func TestNutritionMigrationPreservesManualValues(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	db, err := sqlx.Connect("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	conn, err := db.Connx(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()

	exec := func(query string) {
		t.Helper()
		if _, err := conn.ExecContext(t.Context(), query); err != nil {
			t.Fatal(err)
		}
	}
	apply := func(name string) {
		t.Helper()
		sql, err := os.ReadFile(filepath.Join(migrationDir, name))
		if err != nil {
			t.Fatal(err)
		}
		exec(string(sql))
	}
	schema := fmt.Sprintf("nutrition_migration_%d", time.Now().UnixNano())
	exec("CREATE SCHEMA " + schema)
	defer func() {
		if _, err := db.Exec("DROP SCHEMA " + schema + " CASCADE"); err != nil {
			t.Errorf("schema cleanup: %v", err)
		}
	}()
	exec("SET search_path TO " + schema)
	apply("001_initial.up.sql")
	apply("002_restaurant_contacts.up.sql")
	apply("003_normalize_nutrition.up.sql")
	apply("004_schema_improvements.up.sql")
	exec(`
INSERT INTO categories(name) VALUES ('Menu');
INSERT INTO dishes(category_id, name, portion_weight, price) VALUES
    (1, 'Manual', 100, 100), (1, 'Saved', 100, 100), (1, 'Automatic', 100, 100);
INSERT INTO dish_nutrition(dish_id, is_manual) VALUES (1, true), (2, false), (3, false);
INSERT INTO dish_nutrition_manual VALUES (1, 44.25, 1, 2, 3), (2, 55.50, 4, 5, 6);
`)

	check := func(query string) {
		t.Helper()
		var matches int
		if err := conn.GetContext(t.Context(), &matches, query); err != nil || matches != 3 {
			t.Fatalf("nutrition: matched %d of 3 dishes: %v", matches, err)
		}
	}
	const merged = `
SELECT count(*) FROM dish_nutrition n
WHERE (dish_id = 1 AND is_manual AND (calories, protein, fat, carbohydrates) = (44.25, 1, 2, 3))
   OR (dish_id = 2 AND NOT is_manual AND (calories, protein, fat, carbohydrates) = (55.50, 4, 5, 6))
   OR (dish_id = 3 AND NOT is_manual AND (calories, protein, fat, carbohydrates) IS NULL)`
	const split = `
SELECT count(*) FROM dish_nutrition n LEFT JOIN dish_nutrition_manual m USING (dish_id)
WHERE (n.dish_id = 1 AND is_manual AND (m.calories, m.protein, m.fat, m.carbohydrates) = (44.25, 1, 2, 3))
   OR (n.dish_id = 2 AND NOT is_manual AND (m.calories, m.protein, m.fat, m.carbohydrates) = (55.50, 4, 5, 6))
   OR (n.dish_id = 3 AND NOT is_manual AND m.dish_id IS NULL)`

	apply("005_simplify_nutrition.up.sql")
	check(merged)
	apply("005_simplify_nutrition.down.sql")
	check(split)
	apply("005_simplify_nutrition.up.sql")
	check(merged)
}
