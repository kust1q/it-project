package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/lib/pq"
)

func (r *PostgresRepository) CheckSeedTarget(ctx context.Context) error {
	tx, err := r.db.BeginTxx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return fmt.Errorf("seed.begin: %w", err)
	}
	defer tx.Rollback()

	var schema string
	if err := tx.GetContext(ctx, &schema, "SELECT coalesce(current_schema(), '')"); err != nil {
		return fmt.Errorf("seed.schema: %w", err)
	}
	if schema == "" {
		return errors.New("seed: no accessible target schema")
	}

	if _, err := tx.ExecContext(ctx, "SELECT set_config('search_path', quote_ident($1), true)", schema); err != nil {
		return fmt.Errorf("seed.searchPath: %w", err)
	}
	const ready = `
 SELECT to_regprocedure('refresh_daily_dish_views()') IS NOT NULL
    AND to_regprocedure('report_category_popularity(timestamptz,timestamptz,bigint,bigint,text)') IS NOT NULL
    AND to_regclass('daily_dish_views') IS NOT NULL
    AND to_regclass('daily_dish_views_refresh') IS NOT NULL`
	var migrated bool
	if err := tx.GetContext(ctx, &migrated, ready); err != nil {
		return fmt.Errorf("seed.checkMigrations: %w", err)
	}
	if !migrated {
		return fmt.Errorf("seed: apply migrations through 020 in schema %q before loading", schema)
	}

	tables := []string{
		"restaurant", "restaurant_contacts", "restaurant_working_time", "restaurant_photos",
		"categories", "dishes", "dish_photos", "ingredients", "dish_ingredients",
		"allergens", "ingredient_allergens", "dish_nutrition", "admins", "promotions",
		"promotion_dishes", "dish_views", "dish_of_day", "audit_log", "daily_dish_views",
	}
	for _, name := range tables {
		var occupied bool
		query := "SELECT EXISTS (SELECT 1 FROM " + pq.QuoteIdentifier(schema) + "." + pq.QuoteIdentifier(name) + ")"
		if err := tx.GetContext(ctx, &occupied, query); err != nil {
			return fmt.Errorf("seed.checkTable %s: %w", name, err)
		}
		if occupied {
			return fmt.Errorf("seed: %s.%s is not empty; use an empty migrated database", schema, name)
		}
	}
	return tx.Commit()
}
