package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/lib/pq"

	"project/internal/domain/entity"
	"project/internal/domain/errs"

	"database/sql"
	"errors"
)

func (r *PostgresRepository) ListDishes(ctx context.Context, categoryID int64, search string) ([]entity.Dish, error) {
	const query = `
  SELECT id, version, category_id, name, description, portion_weight, price,
         is_archived, stopped_until, created_at, signature_since
  FROM dishes
  WHERE ($1::bigint = 0 OR category_id = $1)
    AND ($2 = '' OR name ILIKE '%' || $2 || '%')
  ORDER BY id`
	var rows []dishRow
	if err := sqlx.SelectContext(ctx, r.db, &rows, query, categoryID, search); err != nil {
		return nil, fmt.Errorf("postgres.ListDishes.select: %w", err)
	}
	return convertSlice(rows, dishRow.toEntity), nil
}

func (r *PostgresRepository) GetDish(ctx context.Context, id int64) (entity.Dish, error) {
	const query = `
  SELECT id, version, category_id, name, description, portion_weight, price,
         is_archived, stopped_until, created_at, signature_since
  FROM dishes WHERE id = $1`
	var row dishRow
	if err := r.db.GetContext(ctx, &row, query, id); err != nil {
		return entity.Dish{}, fmt.Errorf("postgres.GetDish.select: %w", notFound(err))
	}
	return row.toEntity(), nil
}
func (r *PostgresRepository) CreateDish(ctx context.Context, adminID int64, d entity.Dish) (int64, error) {
	const query = `
  INSERT INTO dishes (category_id, name, description, portion_weight, price, signature_since)
  VALUES ($1, $2, COALESCE($3, ''), $4, $5, $6) RETURNING id`
	id, err := r.writeDish(ctx, adminID, d, func(tx *sqlx.Tx) (int64, error) {
		var id int64
		err := tx.GetContext(ctx, &id, query, d.CategoryID, d.Name, d.Description, d.PortionWeight, d.Price, d.SignatureSince)
		return id, err
	})
	if err != nil {
		return 0, fmt.Errorf("postgres.CreateDish.write: %w", writeError(err, errs.ErrInvalid))
	}
	return id, nil
}

func (r *PostgresRepository) UpdateDish(ctx context.Context, adminID, id int64, d entity.Dish) (int64, error) {
	const query = `
		UPDATE dishes
		SET category_id = COALESCE($2, category_id),
		    name = COALESCE($3, name),
		    description = COALESCE($4, description),
		    portion_weight = COALESCE($5, portion_weight),
		    price = COALESCE($6, price),
		    signature_since = CASE
		        WHEN $7::boolean IS NULL THEN signature_since
		        WHEN $7 THEN COALESCE(signature_since, $8)
		        ELSE NULL
		    END,
		    version = version + 1
		WHERE id = $1 AND version = $9
		RETURNING id`

	result, err := r.writeDish(ctx, adminID, d, func(tx *sqlx.Tx) (int64, error) {
		var savedID int64
		err := tx.GetContext(ctx, &savedID, query,
			id, d.CategoryID, d.Name, d.Description, d.PortionWeight,
			d.Price, d.IsSignature, d.SignatureSince, d.Version,
		)
		if err == nil {
			return savedID, nil
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return 0, err
		}

		var exists bool
		const checkExists = `SELECT EXISTS (SELECT 1 FROM dishes WHERE id = $1)`
		if err := tx.GetContext(ctx, &exists, checkExists, id); err != nil {
			return 0, fmt.Errorf("postgres.UpdateDish.exists: %w", err)
		}
		if exists {
			return 0, errs.ErrConflict
		}
		return 0, errs.ErrNotFound
	})
	if err != nil {
		return 0, fmt.Errorf("postgres.UpdateDish.write: %w", writeError(err, errs.ErrInvalid))
	}
	return result, nil
}

func (r *PostgresRepository) writeDish(ctx context.Context, adminID int64, d entity.Dish, write func(*sqlx.Tx) (int64, error)) (int64, error) {
	tx, err := beginAuditTx(ctx, r.db, adminID)
	if err != nil {
		return 0, fmt.Errorf("postgres.writeDish.begin: %w", err)
	}
	defer tx.Rollback()

	id, err := write(tx)
	if err != nil {
		return 0, fmt.Errorf("postgres.writeDish.save: %w", err)
	}

	if d.Ingredients != nil {
		if _, err = tx.ExecContext(ctx, `DELETE FROM dish_ingredients WHERE dish_id=$1`, id); err != nil {
			return 0, fmt.Errorf("postgres.writeDish.clearIngredients: %w", err)
		}
		for _, i := range *d.Ingredients {
			if _, err = tx.ExecContext(ctx, `INSERT INTO dish_ingredients(dish_id,ingredient_id,weight) VALUES($1,$2,$3)`, id, i.ID, i.Weight); err != nil {
				return 0, fmt.Errorf("postgres.writeDish.insertIngredient: %w", err)
			}
		}
	}
	if n := d.Nutrition; n != nil {
		if n.IsManual {
			_, err = tx.ExecContext(ctx, `
    INSERT INTO dish_nutrition (dish_id, is_manual, calories, protein, fat, carbohydrates)
    VALUES ($1, true, $2, $3, $4, $5)
    ON CONFLICT (dish_id) DO UPDATE SET is_manual = true,
     calories = EXCLUDED.calories, protein = EXCLUDED.protein,
     fat = EXCLUDED.fat, carbohydrates = EXCLUDED.carbohydrates`,
				id, n.Calories, n.Protein, n.Fat, n.Carbohydrates)
		} else {
			_, err = tx.ExecContext(ctx, `
    INSERT INTO dish_nutrition (dish_id, is_manual) VALUES ($1, false)
    ON CONFLICT (dish_id) DO UPDATE SET is_manual = false`, id)
		}
		if err != nil {
			return 0, fmt.Errorf("postgres.writeDish.nutrition: %w", err)
		}
	}

	if err = tx.Commit(); err != nil {
		return 0, fmt.Errorf("postgres.writeDish.commit: %w", err)
	}
	return id, nil
}

func (r *PostgresRepository) UpdateDishAvailability(ctx context.Context, adminID, id int64, archived *bool, stoppedUntil *time.Time) error {
	tx, err := beginAuditTx(ctx, r.db, adminID)
	if err != nil {
		return fmt.Errorf("postgres.UpdateDishAvailability.begin: %w", err)
	}
	defer tx.Rollback()

	const query = `
    UPDATE dishes
    SET is_archived = COALESCE($2, is_archived),
        stopped_until = CASE
            WHEN $2 IS NULL THEN $3
            ELSE stopped_until
        END,
        version = version + CASE
            WHEN $2 IS NOT NULL AND is_archived IS DISTINCT FROM $2 THEN 1
            WHEN $2 IS NULL AND stopped_until IS DISTINCT FROM $3 THEN 1
            ELSE 0
        END
    WHERE id = $1
    RETURNING id`
	if err := tx.GetContext(ctx, &id, query, id, archived, stoppedUntil); err != nil {
		return fmt.Errorf("postgres.UpdateDishAvailability.update: %w", writeError(notFound(err), errs.ErrInvalid))
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("postgres.UpdateDishAvailability.commit: %w", writeError(err, errs.ErrInvalid))
	}
	return nil
}

func (r *PostgresRepository) DeleteDish(ctx context.Context, adminID, id int64) ([]string, error) {
	tx, err := beginAuditTx(ctx, r.db, adminID)
	if err != nil {
		return nil, fmt.Errorf("postgres.DeleteDish.begin: %w", err)
	}
	defer tx.Rollback()
	var found int64
	if err = tx.GetContext(ctx, &found, `SELECT id FROM dishes WHERE id=$1 FOR UPDATE`, id); err != nil {
		return nil, fmt.Errorf("postgres.DeleteDish.lock: %w", writeError(notFound(err), errs.ErrConflict))
	}
	keys := []string{}
	if err = tx.SelectContext(ctx, &keys, `SELECT object_key FROM dish_photos WHERE dish_id=$1`, id); err != nil {
		return nil, fmt.Errorf("postgres.DeleteDish.photos: %w", err)
	}
	var promotionIDs []int64
	if err = tx.SelectContext(ctx, &promotionIDs, `
  SELECT p.id FROM promotions p JOIN promotion_dishes pd ON pd.promotion_id = p.id
  WHERE pd.dish_id = $1 ORDER BY p.id FOR UPDATE OF p`, id); err != nil {
		return nil, fmt.Errorf("postgres.DeleteDish.lockPromotions: %w", writeError(err, errs.ErrConflict))
	}
	if _, err = tx.ExecContext(ctx, `DELETE FROM dishes WHERE id=$1`, id); err != nil {
		return nil, fmt.Errorf("postgres.DeleteDish.delete: %w", writeError(err, errs.ErrConflict))
	}
	if len(promotionIDs) > 0 {
		if _, err = tx.ExecContext(ctx, `
  UPDATE promotions p SET is_enabled = false
  WHERE p.id = ANY($1) AND p.is_enabled AND NOT p.applies_to_all
    AND NOT EXISTS (SELECT 1 FROM promotion_dishes pd WHERE pd.promotion_id = p.id)`, pq.Array(promotionIDs)); err != nil {
			return nil, fmt.Errorf("postgres.DeleteDish.disableEmptyPromotions: %w", writeError(err, errs.ErrConflict))
		}
	}
	if err = tx.Commit(); err != nil {
		return nil, fmt.Errorf("postgres.DeleteDish.commit: %w", writeError(err, errs.ErrConflict))
	}
	return keys, nil
}
