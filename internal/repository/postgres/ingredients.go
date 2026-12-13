package postgres

import (
	"context"
	"fmt"

	"github.com/jmoiron/sqlx"
	"github.com/lib/pq"

	"project/internal/domain/entity"
	"project/internal/domain/errs"
)

func (r *PostgresRepository) ListIngredients(ctx context.Context, f entity.IngredientFilter) ([]entity.Ingredient, error) {
	order := map[string]string{
		"": "name ASC, id", "name": "name ASC, id", "-name": "name DESC, id",
		"calories": "calories ASC, id", "-calories": "calories DESC, id",
	}[f.Sort]
	if order == "" {
		return nil, fmt.Errorf("postgres.ListIngredients.sort: %w", errs.ErrInvalid)
	}
	query := `
  SELECT id, name, calories, protein, fat, carbohydrates
  FROM ingredients WHERE $1 = '' OR strpos(lower(name), lower($1)) > 0
  ORDER BY ` + order + ` LIMIT $2 OFFSET $3`
	var rows []ingredientRow
	if err := r.db.SelectContext(ctx, &rows, query, f.Search, f.Limit, (f.Page-1)*f.Limit); err != nil {
		return nil, fmt.Errorf("postgres.ListIngredients.select: %w", err)
	}
	items := convertSlice(rows, ingredientRow.toEntity)
	if err := loadIngredientAllergens(ctx, r.db, items); err != nil {
		return nil, fmt.Errorf("postgres.ListIngredients.allergens: %w", err)
	}
	return items, nil
}

func (r *PostgresRepository) GetIngredient(ctx context.Context, id int64) (entity.Ingredient, error) {
	var row ingredientRow
	if err := r.db.GetContext(ctx, &row, `
  SELECT id, name, calories, protein, fat, carbohydrates FROM ingredients WHERE id = $1`, id); err != nil {
		return entity.Ingredient{}, fmt.Errorf("postgres.GetIngredient.select: %w", notFound(err))
	}
	items := []entity.Ingredient{row.toEntity()}
	if err := loadIngredientAllergens(ctx, r.db, items); err != nil {
		return entity.Ingredient{}, fmt.Errorf("postgres.GetIngredient.allergens: %w", err)
	}
	return items[0], nil
}

func (r *PostgresRepository) CreateIngredient(ctx context.Context, in entity.IngredientInput) (entity.Ingredient, error) {
	const query = `
  INSERT INTO ingredients (name, calories, protein, fat, carbohydrates)
  VALUES ($1, $2, $3, $4, $5)
  RETURNING id, name, calories, protein, fat, carbohydrates`
	var items []entity.Ingredient
	err := r.writeWithAudit(ctx, func(tx *sqlx.Tx) error {
		var row ingredientRow
		if err := sqlx.GetContext(ctx, tx, &row, query, in.Name, in.Calories, in.Protein, in.Fat, in.Carbohydrates); err != nil {
			return fmt.Errorf("postgres.CreateIngredient.insert: %w", err)
		}
		if in.AllergenIDs != nil {
			if _, err := tx.ExecContext(ctx, `
    INSERT INTO ingredient_allergens (ingredient_id, allergen_id)
    SELECT $1::bigint, unnest($2::bigint[])`, row.ID, pq.Array(*in.AllergenIDs)); err != nil {
				return fmt.Errorf("postgres.CreateIngredient.linkAllergens: %w", err)
			}
		}
		items = []entity.Ingredient{row.toEntity()}
		return loadIngredientAllergens(ctx, tx, items)
	})
	if err != nil {
		return entity.Ingredient{}, fmt.Errorf("postgres.CreateIngredient.write: %w", writeError(err, errs.ErrInvalid))
	}
	return items[0], nil
}

func (r *PostgresRepository) UpdateIngredient(ctx context.Context, id int64, in entity.IngredientInput) (entity.Ingredient, error) {
	const query = `
  UPDATE ingredients SET name = COALESCE($2, name),
   calories = COALESCE($3, calories), protein = COALESCE($4, protein),
   fat = COALESCE($5, fat), carbohydrates = COALESCE($6, carbohydrates)
  WHERE id = $1 RETURNING id, name, calories, protein, fat, carbohydrates`
	var items []entity.Ingredient
	err := r.writeWithAudit(ctx, func(tx *sqlx.Tx) error {
		var row ingredientRow
		if err := sqlx.GetContext(ctx, tx, &row, query, id, in.Name, in.Calories, in.Protein, in.Fat, in.Carbohydrates); err != nil {
			return fmt.Errorf("postgres.UpdateIngredient.update: %w", notFound(err))
		}
		if in.AllergenIDs != nil {
			ids := pq.Array(*in.AllergenIDs)
			if _, err := tx.ExecContext(ctx, `
    DELETE FROM ingredient_allergens WHERE ingredient_id = $1
    AND NOT (allergen_id = ANY(COALESCE($2::bigint[], '{}')))`, id, ids); err != nil {
				return fmt.Errorf("postgres.UpdateIngredient.unlinkAllergens: %w", err)
			}
			if _, err := tx.ExecContext(ctx, `
    INSERT INTO ingredient_allergens (ingredient_id, allergen_id)
    SELECT $1::bigint, unnest($2::bigint[]) ON CONFLICT DO NOTHING`, id, ids); err != nil {
				return fmt.Errorf("postgres.UpdateIngredient.linkAllergens: %w", err)
			}
		}
		items = []entity.Ingredient{row.toEntity()}
		return loadIngredientAllergens(ctx, tx, items)
	})
	if err != nil {
		return entity.Ingredient{}, fmt.Errorf("postgres.UpdateIngredient.write: %w", writeError(err, errs.ErrInvalid))
	}
	return items[0], nil
}

func (r *PostgresRepository) DeleteIngredient(ctx context.Context, id int64) error {
	err := r.writeWithAudit(ctx, func(tx *sqlx.Tx) error {
		return tx.QueryRowxContext(ctx, `DELETE FROM ingredients WHERE id = $1 RETURNING id`, id).Scan(&id)
	})
	if err != nil {
		return fmt.Errorf("postgres.DeleteIngredient.delete: %w", writeError(notFound(err), errs.ErrIngredientInUse))
	}
	return nil
}

func loadIngredientAllergens(ctx context.Context, db sqlx.QueryerContext, items []entity.Ingredient) error {
	if len(items) == 0 {
		return nil
	}
	ids := make([]int64, 0, len(items))
	byID := make(map[int64]*entity.Ingredient, len(items))
	for i := range items {
		item := &items[i]
		ids = append(ids, item.ID)
		byID[item.ID] = item
	}
	var rows []ingredientAllergenRow
	if err := sqlx.SelectContext(ctx, db, &rows, `
  SELECT ia.ingredient_id, a.id, a.name
  FROM ingredient_allergens ia JOIN allergens a ON a.id = ia.allergen_id
  WHERE ia.ingredient_id = ANY($1) ORDER BY ia.ingredient_id, a.name, a.id`, pq.Array(ids)); err != nil {
		return fmt.Errorf("postgres.loadIngredientAllergens.select: %w", err)
	}
	for _, row := range rows {
		item := byID[row.IngredientID]
		item.Allergens = append(item.Allergens, row.allergenRow.toEntity())
	}
	return nil
}
