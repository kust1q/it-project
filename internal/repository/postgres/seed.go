package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/lib/pq"

	"project/internal/domain/entity"
	"project/internal/seed"
)

func (r *PostgresRepository) CheckSeedTarget(ctx context.Context) error {
	tx, err := r.db.BeginTxx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return fmt.Errorf("seed.begin: %w", err)
	}
	defer tx.Rollback()
	if err := checkSeedTargetTx(ctx, tx); err != nil {
		return err
	}
	return tx.Commit()
}

func checkSeedTargetTx(ctx context.Context, tx *sqlx.Tx) error {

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
	return nil
}

func (r *PostgresRepository) SeedBase(ctx context.Context, in entity.RestaurantInput, catalog seed.Catalog, baseDate time.Time, views SeedViewOptions) (int64, error) {
	if views.Count <= 0 || views.BatchSize <= 0 || baseDate.IsZero() {
		return 0, errors.New("seed.views: expected positive count and batch size and a base date")
	}
	if err := seed.ValidateRestaurant(in); err != nil {
		return 0, err
	}
	if err := catalog.Validate(); err != nil {
		return 0, fmt.Errorf("seed.base.catalog: %w", err)
	}

	offers := seed.Promotions(baseDate)
	if err := seed.ValidatePromotions(offers, catalog.Dishes); err != nil {
		return 0, err
	}
	tx, err := r.db.BeginTxx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return 0, fmt.Errorf("seed.restaurant batch 1 begin: %w", err)
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, "LOCK TABLE restaurant IN SHARE ROW EXCLUSIVE MODE"); err != nil {
		return 0, fmt.Errorf("seed.restaurant batch 1 lock: %w", err)
	}
	if err := checkSeedTargetTx(ctx, tx); err != nil {
		return 0, fmt.Errorf("seed.restaurant batch 1: %w", err)
	}
	var id int64
	if err := tx.GetContext(ctx, &id, `
 INSERT INTO restaurant (name, description, address)
 VALUES ($1, COALESCE($2, ''), $3) RETURNING id`, in.Name, in.Description, in.Address); err != nil {
		return 0, fmt.Errorf("seed.restaurant batch 1 row 1: %w", err)
	}
	for i, c := range in.Contacts {
		if _, err := tx.ExecContext(ctx, `
 INSERT INTO restaurant_contacts (restaurant_id, type, value)
 VALUES ($1, $2, $3)`, id, c.Type, c.Value); err != nil {
			return 0, fmt.Errorf("seed.restaurant batch 1 contact %d: %w", i+1, err)
		}
	}
	for i, d := range in.WorkingTime {
		if _, err := tx.ExecContext(ctx, `
 INSERT INTO restaurant_working_time (restaurant_id, day_of_week, open_time, close_time)
 VALUES ($1, $2, $3, $4)`, id, d.DayOfWeek, d.OpenTime, d.CloseTime); err != nil {
			return 0, fmt.Errorf("seed.restaurant batch 1 schedule row %d (day %d): %w", i+1, d.DayOfWeek, err)
		}
	}
	ids, err := insertSeedCatalog(ctx, tx, catalog)
	if err != nil {
		return 0, err
	}
	dishIDs, err := insertSeedDishes(ctx, tx, catalog.Dishes, ids, baseDate)
	if err != nil {
		return 0, err
	}
	if err := insertSeedPromotions(ctx, tx, offers, dishIDs); err != nil {
		return 0, err
	}
	if err := insertSeedViews(ctx, tx, baseDate, views); err != nil {
		return 0, err
	}
	if _, err := tx.ExecContext(ctx, "CALL refresh_daily_dish_views()"); err != nil {
		return 0, fmt.Errorf("seed.views.refresh: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("seed.base commit: %w", err)
	}
	return id, nil
}
