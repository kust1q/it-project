package postgres

import (
	"context"
	"fmt"

	"github.com/jmoiron/sqlx"
	"github.com/lib/pq"

	"project/internal/domain/entity"
	"project/internal/domain/errs"
)

const promotionSelect = `SELECT p.id, p.name, p.discount_percent, p.starts_at, p.ends_at, p.is_enabled, p.applies_to_all,
 ARRAY(SELECT pd.dish_id FROM promotion_dishes pd WHERE pd.promotion_id = p.id ORDER BY pd.dish_id) AS dish_ids
 FROM promotions p`

func (r *PostgresRepository) ListPromotions(ctx context.Context, f entity.PromotionFilter) ([]entity.Promotion, error) {
	order := map[string]string{
		"": "p.name ASC, p.id", "name": "p.name ASC, p.id", "-name": "p.name DESC, p.id",
		"starts_at": "p.starts_at ASC, p.id", "-starts_at": "p.starts_at DESC, p.id",
		"discount_percent": "p.discount_percent ASC, p.id", "-discount_percent": "p.discount_percent DESC, p.id",
	}[f.Sort]
	if order == "" {
		return nil, fmt.Errorf("postgres.ListPromotions.sort: %w", errs.ErrInvalid)
	}
	var rows []managedPromotionRow
	if err := r.db.SelectContext(ctx, &rows, promotionSelect+` WHERE $1 = '' OR strpos(lower(p.name), lower($1)) > 0 ORDER BY `+order+` LIMIT $2 OFFSET $3`, f.Search, f.Limit, (f.Page-1)*f.Limit); err != nil {
		return nil, fmt.Errorf("postgres.ListPromotions.select: %w", err)
	}
	return convertSlice(rows, managedPromotionRow.toEntity), nil
}

func (r *PostgresRepository) GetPromotion(ctx context.Context, id int64) (entity.Promotion, error) {
	return getPromotion(ctx, r.db, id)
}

func getPromotion(ctx context.Context, q sqlx.QueryerContext, id int64) (entity.Promotion, error) {
	var row managedPromotionRow
	if err := sqlx.GetContext(ctx, q, &row, promotionSelect+` WHERE p.id = $1`, id); err != nil {
		return entity.Promotion{}, fmt.Errorf("postgres.GetPromotion.select: %w", notFound(err))
	}
	return row.toEntity(), nil
}

func (r *PostgresRepository) SavePromotion(ctx context.Context, id int64, in entity.PromotionInput) (entity.Promotion, error) {
	var item entity.Promotion
	err := r.writeWithAudit(ctx, func(tx *sqlx.Tx) error {
		if id == 0 {
			if err := tx.GetContext(ctx, &id, `INSERT INTO promotions (name, discount_percent, starts_at, ends_at, is_enabled, applies_to_all)
    VALUES ($1,$2,$3,$4,$5,$6) RETURNING id`, in.Name, in.DiscountPercent, in.StartsAt, in.EndsAt, in.IsEnabled, in.AppliesToAll); err != nil {
				return fmt.Errorf("postgres.SavePromotion.insert: %w", err)
			}
		} else {
			if err := tx.GetContext(ctx, &id, `UPDATE promotions SET name=$2, discount_percent=$3, starts_at=$4, ends_at=$5, is_enabled=$6, applies_to_all=$7
    WHERE id=$1 RETURNING id`, id, in.Name, in.DiscountPercent, in.StartsAt, in.EndsAt, in.IsEnabled, in.AppliesToAll); err != nil {
				return fmt.Errorf("postgres.SavePromotion.update: %w", notFound(err))
			}
		}
		ids := pq.Array(in.DishIDs)
		if _, err := tx.ExecContext(ctx, `DELETE FROM promotion_dishes WHERE promotion_id=$1 AND NOT (dish_id = ANY($2::bigint[]))`, id, ids); err != nil {
			return fmt.Errorf("postgres.SavePromotion.unlinkDishes: %w", err)
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO promotion_dishes (promotion_id, dish_id) SELECT $1::bigint, unnest($2::bigint[]) ON CONFLICT DO NOTHING`, id, ids); err != nil {
			return fmt.Errorf("postgres.SavePromotion.linkDishes: %w", err)
		}
		var err error
		item, err = getPromotion(ctx, tx, id)
		return err
	})
	if err != nil {
		return entity.Promotion{}, fmt.Errorf("postgres.SavePromotion.write: %w", writeError(err, errs.ErrInvalid))
	}
	return item, nil
}

func (r *PostgresRepository) DeletePromotion(ctx context.Context, id int64) error {
	return r.writeWithAudit(ctx, func(tx *sqlx.Tx) error {
		var deleted int64
		if err := tx.GetContext(ctx, &deleted, `DELETE FROM promotions WHERE id=$1 RETURNING id`, id); err != nil {
			return fmt.Errorf("postgres.DeletePromotion.delete: %w", writeError(notFound(err), errs.ErrConflict))
		}
		return nil
	})
}
