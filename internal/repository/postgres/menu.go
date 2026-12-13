package postgres

import (
	"context"
	"fmt"
)

func (r *PostgresRepository) CreateDishView(ctx context.Context, id int64) error {
	if _, err := r.db.ExecContext(ctx, `INSERT INTO dish_views (dish_id) SELECT id FROM dishes WHERE id = $1`, id); err != nil {
		return fmt.Errorf("postgres.CreateDishView.insert: %w", err)
	}
	return nil
}
