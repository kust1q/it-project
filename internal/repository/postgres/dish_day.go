package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/jmoiron/sqlx"

	"project/internal/domain/entity"
)

func (r *PostgresRepository) TryDishDayLock(ctx context.Context, selectDish func(context.Context) error) (bool, error) {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return false, fmt.Errorf("postgres.TryDishDayLock.begin: %w", err)
	}
	defer tx.Rollback()
	var locked bool
	if err := tx.GetContext(ctx, &locked, `SELECT pg_try_advisory_xact_lock(73194821)`); err != nil {
		return false, fmt.Errorf("postgres.TryDishDayLock.lock: %w", err)
	}
	if !locked {
		return false, nil
	}
	if err := selectDish(context.WithValue(ctx, dishDayTxKey{}, tx)); err != nil {
		return false, err
	}
	if err := tx.Commit(); err != nil {
		return false, fmt.Errorf("postgres.TryDishDayLock.commit: %w", err)
	}
	return true, nil
}

func (r *PostgresRepository) dishDB(ctx context.Context) sqlx.ExtContext {
	if tx, ok := ctx.Value(dishDayTxKey{}).(*sqlx.Tx); ok {
		return tx
	}
	return r.db
}

func (r *PostgresRepository) GetDishDay(ctx context.Context) (*entity.DishDaySelection, error) {
	var row dishDayRow
	err := sqlx.GetContext(ctx, r.dishDB(ctx), &row, `SELECT dish_id, selected_at FROM dish_of_day`)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("postgres.GetDishDay.select: %w", err)
	}
	selection := entity.DishDaySelection(row)
	return &selection, nil
}

func (r *PostgresRepository) ListDishViewStats(ctx context.Context, from, until time.Time) ([]entity.DishViewStats, error) {
	var rows []dishViewStatsRow
	if err := r.db.SelectContext(ctx, &rows, `
  SELECT DISTINCT ON (dish_id) dish_id, count(*) OVER (PARTITION BY dish_id) AS view_count,
         min(viewed_at) OVER (PARTITION BY dish_id) AS first_view, viewed_at AS last_view, id AS last_id
  FROM dish_views WHERE viewed_at >= $1 AND viewed_at <= $2
  ORDER BY dish_id, viewed_at DESC, id DESC`, from, until); err != nil {
		return nil, fmt.Errorf("postgres.ListDishViewStats.select: %w", err)
	}
	return convertSlice(rows, dishViewStatsRow.toEntity), nil
}

func (r *PostgresRepository) UpsertDishDay(ctx context.Context, selection entity.DishDaySelection) (bool, error) {
	result, err := r.dishDB(ctx).ExecContext(ctx, `
  INSERT INTO dish_of_day(dish_id, selected_at)
  SELECT id, $2 FROM dishes
  WHERE id = $1 AND NOT is_archived AND (stopped_until IS NULL OR stopped_until <= $2)
  FOR SHARE SKIP LOCKED
  ON CONFLICT(id) DO UPDATE SET dish_id = EXCLUDED.dish_id, selected_at = EXCLUDED.selected_at`,
		selection.DishID, selection.SelectedAt)
	if err != nil {
		return false, fmt.Errorf("postgres.UpsertDishDay.upsert: %w", err)
	}
	count, err := result.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("postgres.UpsertDishDay.rowsAffected: %w", err)
	}
	return count == 1, nil
}

func (r *PostgresRepository) DeleteDishDay(ctx context.Context) error {
	if _, err := r.dishDB(ctx).ExecContext(ctx, `DELETE FROM dish_of_day`); err != nil {
		return fmt.Errorf("postgres.DeleteDishDay.delete: %w", err)
	}
	return nil
}
