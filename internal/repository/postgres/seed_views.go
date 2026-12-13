package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/lib/pq"

	"project/internal/seed"
)

type SeedViewOptions struct {
	Seed      int64
	Count     int
	BatchSize int
}

func insertSeedViews(ctx context.Context, tx *sqlx.Tx, baseDate time.Time, opts SeedViewOptions) error {
	var eligible []int64
	if err := tx.SelectContext(ctx, &eligible, `
 SELECT id FROM dishes
 WHERE NOT is_archived AND (stopped_until IS NULL OR stopped_until <= $1)
 ORDER BY id`, baseDate); err != nil {
		return fmt.Errorf("seed.views.dishes: %w", err)
	}
	events, err := seed.Views(eligible, baseDate, opts.Seed, opts.Count)
	if err != nil {
		return err
	}
	size := min(opts.Count, opts.BatchSize)
	ids := make([]int64, 0, min(size, 10000))
	seconds := make([]int64, 0, cap(ids))
	written, batch := 0, 0
	flush := func() error {
		batch++
		result, err := tx.ExecContext(ctx, `
 INSERT INTO dish_views(dish_id,viewed_at)
 SELECT dish_id,to_timestamp(epoch_seconds)
 FROM unnest($1::bigint[],$2::bigint[]) AS v(dish_id,epoch_seconds)`, pq.Array(ids), pq.Array(seconds))
		if err != nil {
			return fmt.Errorf("seed.views batch %d rows %d-%d: %w", batch, written+1, written+len(ids), err)
		}
		n, err := result.RowsAffected()
		if err != nil {
			return fmt.Errorf("seed.views batch %d count: %w", batch, err)
		}
		if n != int64(len(ids)) {
			return fmt.Errorf("seed.views batch %d: wrote %d of %d", batch, n, len(ids))
		}
		written += len(ids)
		ids, seconds = ids[:0], seconds[:0]
		return nil
	}
	for event := range events {
		if err := ctx.Err(); err != nil {
			return fmt.Errorf("seed.views batch %d: %w", batch+1, err)
		}
		ids = append(ids, event.DishID)
		seconds = append(seconds, event.ViewedAt.Unix())
		if len(ids) == size {
			if err := flush(); err != nil {
				return err
			}
		}
	}
	if len(ids) > 0 {
		if err := flush(); err != nil {
			return err
		}
	}
	if written != opts.Count {
		return fmt.Errorf("seed.views: wrote %d of %d", written, opts.Count)
	}
	return nil
}
