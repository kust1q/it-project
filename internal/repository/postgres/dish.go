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
	"project/internal/domain/errs"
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
	tx, err := beginAuditTx(ctx, r.db, adminID)
	if err != nil {
		return 0, fmt.Errorf("postgres.CreateDish.begin: %w", err)
	}
	defer tx.Rollback()

	const query = `
  INSERT INTO dishes (category_id, name, description, portion_weight, price, signature_since)
  VALUES ($1, $2, COALESCE($3, ''), $4, $5, $6) RETURNING id`
	var id int64
	if err := tx.GetContext(ctx, &id, query, d.CategoryID, d.Name, d.Description, d.PortionWeight, d.Price, d.SignatureSince); err != nil {
		return 0, fmt.Errorf("postgres.CreateDish.insert: %w", writeError(err, errs.ErrInvalid))
	}
	if _, err := saveDishDetails(ctx, tx, id, d); err != nil {
		return 0, fmt.Errorf("postgres.CreateDish.details: %w", writeError(err, errs.ErrInvalid))
	}
	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("postgres.CreateDish.commit: %w", writeError(err, errs.ErrInvalid))
	}
	return id, nil
}

func (r *PostgresRepository) UpdateDish(ctx context.Context, adminID, id int64, d entity.Dish) (int64, error) {
	tx, err := beginAuditTx(ctx, r.db, adminID)
	if err != nil {
		return 0, fmt.Errorf("postgres.UpdateDish.begin: %w", err)
	}
	defer tx.Rollback()

	var version int64
	if err := tx.GetContext(ctx, &version, `SELECT version FROM dishes WHERE id = $1 FOR UPDATE`, id); err != nil {
		return 0, fmt.Errorf("postgres.UpdateDish.lock: %w", writeError(notFound(err), errs.ErrInvalid))
	}
	if version != d.Version {
		return 0, fmt.Errorf("postgres.UpdateDish.version: %w", errs.ErrConflict)
	}

	detailsChanged, err := saveDishDetails(ctx, tx, id, d)
	if err != nil {
		return 0, fmt.Errorf("postgres.UpdateDish.details: %w", writeError(err, errs.ErrInvalid))
	}
	const query = `
  UPDATE dishes
  SET category_id = COALESCE($2, category_id),
      name = COALESCE($3, name),
      description = COALESCE($4, description),
      portion_weight = COALESCE($5::numeric(10,2), portion_weight),
      price = COALESCE($6::numeric(12,2), price),
      signature_since = CASE WHEN $7::boolean IS NULL THEN signature_since
                            WHEN $7 THEN COALESCE(signature_since, $8) ELSE NULL END,
      version = version + 1
  WHERE id = $1 AND (
      $9::boolean
      OR COALESCE($2, category_id) IS DISTINCT FROM category_id
      OR COALESCE($3, name) IS DISTINCT FROM name
      OR COALESCE($4, description) IS DISTINCT FROM description
      OR COALESCE($5::numeric(10,2), portion_weight) IS DISTINCT FROM portion_weight
      OR COALESCE($6::numeric(12,2), price) IS DISTINCT FROM price
      OR ($7::boolean IS NOT NULL AND $7 IS DISTINCT FROM (signature_since IS NOT NULL))
  )`
	if _, err := tx.ExecContext(ctx, query, id, d.CategoryID, d.Name, d.Description, d.PortionWeight, d.Price, d.IsSignature, d.SignatureSince, detailsChanged); err != nil {
		return 0, fmt.Errorf("postgres.UpdateDish.update: %w", writeError(err, errs.ErrInvalid))
	}
	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("postgres.UpdateDish.commit: %w", writeError(err, errs.ErrInvalid))
	}
	return id, nil
}

func saveDishDetails(ctx context.Context, tx *sqlx.Tx, id int64, d entity.Dish) (bool, error) {
	changed := false
	if d.Ingredients != nil {
		ids := make([]int64, 0, len(*d.Ingredients))
		weights := make([]float64, 0, len(*d.Ingredients))
		for _, ingredient := range *d.Ingredients {
			ids = append(ids, ingredient.ID)
			weights = append(weights, ingredient.Weight)
		}

		const query = `
  WITH removed AS (
      DELETE FROM dish_ingredients WHERE dish_id = $1 AND NOT (ingredient_id = ANY($2::bigint[]))
      RETURNING 1
  ), saved AS (
      INSERT INTO dish_ingredients (dish_id, ingredient_id, weight)
      SELECT $1, ingredient_id, weight FROM unnest($2::bigint[], $3::numeric[]) AS input(ingredient_id, weight)
      ON CONFLICT (dish_id, ingredient_id) DO UPDATE SET weight = EXCLUDED.weight
      WHERE dish_ingredients.weight IS DISTINCT FROM EXCLUDED.weight
      RETURNING 1
  )
  SELECT EXISTS (SELECT 1 FROM removed) OR EXISTS (SELECT 1 FROM saved)`
		if err := tx.GetContext(ctx, &changed, query, id, pq.Array(ids), pq.Array(weights)); err != nil {
			return false, fmt.Errorf("postgres.saveDishDetails.ingredients: %w", err)
		}
	}
	if n := d.Nutrition; n != nil {
		const query = `
  WITH saved AS (
      INSERT INTO dish_nutrition (dish_id, is_manual, calories, protein, fat, carbohydrates)
      VALUES ($1, $2, $3, $4, $5, $6)
      ON CONFLICT (dish_id) DO UPDATE SET
          is_manual = EXCLUDED.is_manual,
          calories = COALESCE(EXCLUDED.calories, dish_nutrition.calories),
          protein = COALESCE(EXCLUDED.protein, dish_nutrition.protein),
          fat = COALESCE(EXCLUDED.fat, dish_nutrition.fat),
          carbohydrates = COALESCE(EXCLUDED.carbohydrates, dish_nutrition.carbohydrates)
      WHERE dish_nutrition.is_manual IS DISTINCT FROM EXCLUDED.is_manual
         OR (EXCLUDED.is_manual AND
             (dish_nutrition.calories, dish_nutrition.protein, dish_nutrition.fat, dish_nutrition.carbohydrates)
             IS DISTINCT FROM (EXCLUDED.calories, EXCLUDED.protein, EXCLUDED.fat, EXCLUDED.carbohydrates))
      RETURNING 1
  )
  SELECT EXISTS (SELECT 1 FROM saved)`
		var nutritionChanged bool
		if err := tx.GetContext(ctx, &nutritionChanged, query, id, n.IsManual, n.Calories, n.Protein, n.Fat, n.Carbohydrates); err != nil {
			return false, fmt.Errorf("postgres.saveDishDetails.nutrition: %w", err)
		}
		changed = changed || nutritionChanged
	}
	return changed, nil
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
            WHEN $2::boolean IS NULL THEN $3
            ELSE stopped_until
        END,
        version = version + 1
    WHERE id = $1 AND (
        ($2::boolean IS NOT NULL AND is_archived IS DISTINCT FROM $2)
        OR ($2::boolean IS NULL AND stopped_until IS DISTINCT FROM $3)
    )
    RETURNING id`
	if err := tx.GetContext(ctx, &id, query, id, archived, stoppedUntil); errors.Is(err, sql.ErrNoRows) {
		if err := tx.GetContext(ctx, &id, `SELECT id FROM dishes WHERE id = $1 FOR UPDATE`, id); err != nil {
			return fmt.Errorf("postgres.UpdateDishAvailability.find: %w", writeError(notFound(err), errs.ErrInvalid))
		}
	} else if err != nil {
		return fmt.Errorf("postgres.UpdateDishAvailability.update: %w", writeError(err, errs.ErrInvalid))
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
