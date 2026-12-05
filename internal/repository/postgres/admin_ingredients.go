package postgres

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"github.com/jmoiron/sqlx"
	"github.com/lib/pq"

	"project/internal/domain/entity"
	"project/internal/domain/errs"
)

type IngredientRepository struct{ db *sqlx.DB }

func NewIngredientRepository(db *sqlx.DB) *IngredientRepository { return &IngredientRepository{db: db} }

func ingredientError(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return errs.ErrNotFound
	}
	var e *pq.Error
	if errors.As(err, &e) {
		switch {
		case e.Code == "23505" && e.Constraint == "ingredients_name_key":
			return errs.ErrIngredientName
		case e.Code == "23503" && e.Constraint == "dish_ingredients_ingredient_id_fkey":
			return errs.ErrIngredientUsed
		case e.Code == "23503" && e.Constraint == "ingredient_allergens_allergen_id_fkey":
			return errs.ErrUnknownAllergen
		case e.Code == "23514" || e.Code == "22003" || e.Code == "23502":
			return errs.ErrInvalid
		}
	}
	return err
}

const ingredientJSON = `jsonb_build_object(
	'id', i.id, 'name', i.name, 'calories', i.calories,
	'protein', i.protein, 'fat', i.fat, 'carbohydrates', i.carbohydrates,
	'allergens', COALESCE((
		SELECT jsonb_agg(jsonb_build_object('id', a.id, 'name', a.name) ORDER BY a.name, a.id)
		FROM ingredient_allergens ia
		JOIN allergens a ON a.id = ia.allergen_id
		WHERE ia.ingredient_id = i.id
	), '[]'::jsonb))`

func (r *IngredientRepository) Ingredients(
	ctx context.Context,
	f entity.IngredientFilter,
) ([]entity.Ingredient, error) {
	order := map[string]string{
		"":          "i.name ASC, i.id ASC",
		"name":      "i.name ASC, i.id ASC",
		"-name":     "i.name DESC, i.id ASC",
		"calories":  "i.calories ASC, i.id ASC",
		"-calories": "i.calories DESC, i.id ASC",
	}[f.Sort]
	if order == "" {
		return nil, errs.ErrInvalid
	}
	query := `SELECT ` + ingredientJSON + `
		FROM ingredients i
		WHERE $1 = '' OR strpos(lower(i.name), lower($1)) > 0
		ORDER BY ` + order + ` LIMIT $2 OFFSET $3`
	rows, err := r.db.QueryContext(ctx, query, f.Search, f.Limit, (f.Page-1)*f.Limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]entity.Ingredient, 0)
	for rows.Next() {
		var raw []byte
		if err := rows.Scan(&raw); err != nil {
			return nil, err
		}
		var item entity.Ingredient
		if err := json.Unmarshal(raw, &item); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func readIngredient(ctx context.Context, db sqlx.ExtContext, id int64) (entity.Ingredient, error) {
	var raw []byte
	query := `SELECT ` + ingredientJSON + ` FROM ingredients i WHERE i.id=$1`
	if err := sqlx.GetContext(ctx, db, &raw, query, id); err != nil {
		return entity.Ingredient{}, ingredientError(err)
	}
	var item entity.Ingredient
	err := json.Unmarshal(raw, &item)
	return item, err
}

func (r *IngredientRepository) Ingredient(ctx context.Context, id int64) (entity.Ingredient, error) {
	return readIngredient(ctx, r.db, id)
}

func replaceIngredientAllergens(ctx context.Context, tx sqlx.ExtContext, id int64, ids []int64) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM ingredient_allergens
		WHERE ingredient_id=$1 AND NOT (allergen_id = ANY($2::bigint[]))`, id, pq.Array(ids)); err != nil {
		return ingredientError(err)
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO ingredient_allergens (ingredient_id, allergen_id)
		SELECT $1::bigint, unnest($2::bigint[])
		ON CONFLICT (ingredient_id, allergen_id) DO NOTHING`, id, pq.Array(ids))
	return ingredientError(err)
}

func (r *IngredientRepository) CreateIngredient(
	ctx context.Context,
	in entity.IngredientInput,
) (entity.Ingredient, error) {
	return r.save(ctx, 0, in)
}

func (r *IngredientRepository) UpdateIngredient(
	ctx context.Context,
	id int64,
	in entity.IngredientInput,
) (entity.Ingredient, error) {
	return r.save(ctx, id, in)
}

func (r *IngredientRepository) save(
	ctx context.Context,
	id int64,
	in entity.IngredientInput,
) (entity.Ingredient, error) {
	var item entity.Ingredient
	err := catalogWrite(ctx, r.db, func(tx sqlx.ExtContext) error {
		var err error
		if id == 0 {
			const query = `
    INSERT INTO ingredients (name, calories, protein, fat, carbohydrates)
    VALUES ($1, $2, $3, $4, $5)
    RETURNING id
   `
			err = sqlx.GetContext(ctx, tx, &id, query,
				in.Name, in.Calories, in.Protein, in.Fat, in.Carbohydrates)
		} else {
			const query = `
    UPDATE ingredients
    SET name = COALESCE($2, name),
        calories = COALESCE($3, calories),
        protein = COALESCE($4, protein),
        fat = COALESCE($5, fat),
        carbohydrates = COALESCE($6, carbohydrates)
    WHERE id = $1
    RETURNING id
   `
			err = sqlx.GetContext(ctx, tx, &id, query,
				id, in.Name, in.Calories, in.Protein, in.Fat, in.Carbohydrates)
		}
		if err != nil {
			return ingredientError(err)
		}
		if in.AllergenIDs != nil {
			ids := *in.AllergenIDs
			if ids == nil {
				ids = []int64{}
			}
			if err := replaceIngredientAllergens(ctx, tx, id, ids); err != nil {
				return err
			}
		}
		item, err = readIngredient(ctx, tx, id)
		return err
	})
	if err != nil {
		return entity.Ingredient{}, ingredientError(err)
	}
	return item, nil
}

func (r *IngredientRepository) DeleteIngredient(ctx context.Context, id int64) error {
	return ingredientError(catalogWrite(ctx, r.db, func(tx sqlx.ExtContext) error {
		res, err := tx.ExecContext(ctx, `DELETE FROM ingredients WHERE id=$1`, id)
		if err != nil {
			return err
		}
		n, err := res.RowsAffected()
		if err != nil {
			return err
		}
		if n == 0 {
			return errs.ErrNotFound
		}
		return nil
	}))
}
