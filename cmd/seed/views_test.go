package main

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"

	"project/internal/domain/entity"
	"project/internal/repository/postgres"
	"project/internal/seed"
)

func checkViewRollback(t *testing.T, ctx context.Context, db *sqlx.DB, repo *postgres.PostgresRepository, in entity.RestaurantInput, c seed.Catalog, base time.Time, opts postgres.SeedViewOptions) time.Time {
	t.Helper()
	exec := func(q string) {
		t.Helper()
		if _, err := db.ExecContext(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	var before time.Time
	if err := db.GetContext(ctx, &before, "SELECT refreshed_at FROM daily_dish_views_refresh"); err != nil {
		t.Fatal(err)
	}
	expectFailure := func(message string) {
		t.Helper()
		if _, err := repo.SeedBase(ctx, in, c, base, opts); err == nil || !strings.Contains(err.Error(), message) {
			t.Fatalf("expected %s, got %v", message, err)
		}
		var clean bool
		if err := db.GetContext(ctx, &clean, `SELECT refreshed_at=$1
 AND NOT EXISTS(SELECT FROM restaurant) AND NOT EXISTS(SELECT FROM audit_log)
 AND NOT EXISTS(SELECT FROM dish_views) AND NOT EXISTS(SELECT FROM daily_dish_views)
 FROM daily_dish_views_refresh`, before); err != nil || !clean {
			t.Fatalf("incomplete rollback after %s: %v", message, err)
		}
	}
	exec(`CREATE FUNCTION fail_late_batch() RETURNS trigger LANGUAGE plpgsql AS $$
 BEGIN
 IF (SELECT count(*) FROM dish_views)>=2400 THEN RAISE EXCEPTION 'test late batch'; END IF;
 RETURN NULL;
 END; $$;
 CREATE TRIGGER test_late_batch BEFORE INSERT ON dish_views
 FOR EACH STATEMENT EXECUTE FUNCTION fail_late_batch()`)
	expectFailure("batch 3 rows 2401-3600")
	exec("DROP TRIGGER test_late_batch ON dish_views; DROP FUNCTION fail_late_batch()")
	exec("ALTER TABLE daily_dish_views_refresh ADD CONSTRAINT test_fail_refresh CHECK (false) NOT VALID")
	expectFailure("test_fail_refresh")
	exec("ALTER TABLE daily_dish_views_refresh DROP CONSTRAINT test_fail_refresh")
	return before
}

func checkSeedViews(t *testing.T, ctx context.Context, db *sqlx.DB, base, before time.Time, opts postgres.SeedViewOptions) {
	t.Helper()
	var ids []int64
	if err := db.SelectContext(ctx, &ids, "SELECT id FROM dishes WHERE NOT is_archived AND (stopped_until IS NULL OR stopped_until <= $1)", base); err != nil || len(ids) != 108 {
		t.Fatalf("eligible dishes %d: %v", len(ids), err)
	}
	events, err := seed.Views(ids, base, opts.Seed, opts.Count)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := db.QueryxContext(ctx, "SELECT dish_id, viewed_at FROM dish_views ORDER BY id")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	n := 0
	for event := range events {
		n++
		if !rows.Next() {
			t.Fatalf("missing view %d: %v", n, rows.Err())
		}
		var id int64
		var at time.Time
		if err := rows.Scan(&id, &at); err != nil || event.DishID != id || !event.ViewedAt.Equal(at) {
			t.Fatalf("wrong view %d: %v", n, err)
		}
	}
	if rows.Next() || rows.Err() != nil || n != opts.Count {
		t.Fatalf("unexpected view count after %d: %v", n, rows.Err())
	}
	var ok bool
	err = db.GetContext(ctx, &ok, `WITH raw AS (
 SELECT (viewed_at AT TIME ZONE 'Europe/Moscow')::date AS view_date,dish_id,count(*) AS view_count
 FROM dish_views GROUP BY 1,2)
 SELECT refreshed_at>$1 AND NOT EXISTS (
 SELECT FROM raw r FULL JOIN daily_dish_views d USING(view_date,dish_id)
 WHERE r.view_count IS DISTINCT FROM d.view_count)
 FROM daily_dish_views_refresh`, before)
	if err != nil || !ok {
		t.Fatalf("daily statistics mismatch: %v", err)
	}
	t.Logf("verified %d views, batch size %d, daily statistics and rollback", n, opts.BatchSize)
}
