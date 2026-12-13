package postgres

import (
	"context"
	"fmt"

	"github.com/jmoiron/sqlx"
	"github.com/lib/pq"

	"project/internal/seed"
)

func insertSeedPromotions(ctx context.Context, tx *sqlx.Tx, offers []seed.Promotion, dishIDs map[string]int64) error {
	for i, p := range offers {
		var id int64
		if err := tx.GetContext(ctx, &id, `
 INSERT INTO promotions(name,discount_percent,starts_at,ends_at,is_enabled,applies_to_all)
 VALUES ($1,$2,$3,$4,$5,$6) RETURNING id`, p.Name, p.DiscountPercent, p.StartsAt, p.EndsAt, p.Enabled, p.All); err != nil {
			return fmt.Errorf("seed.promotions row %d (%s): %w", i+1, p.Name, err)
		}
		if p.All {
			continue
		}
		ids := make([]int64, len(p.DishCodes))
		for j, code := range p.DishCodes {
			dishID, ok := dishIDs[code]
			if !ok {
				return fmt.Errorf("seed.promotion_dishes row %d: missing dish %q", i+1, code)
			}
			ids[j] = dishID
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO promotion_dishes(promotion_id,dish_id)
 SELECT $1,unnest($2::bigint[])`, id, pq.Array(ids)); err != nil {
			return fmt.Errorf("seed.promotion_dishes row %d (%s): %w", i+1, p.Name, err)
		}
	}
	return nil
}
