package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/lib/pq"

	"project/internal/seed"
)

func insertSeedDishes(ctx context.Context, tx *sqlx.Tx, dishes []seed.Dish, ids *seedCatalogIDs, baseDate time.Time) (map[string]int64, error) {
	dishIDs := make(map[string]int64, len(dishes))
	for i, d := range dishes {
		categoryID, ok := ids.categories[d.Category]
		if !ok {
			return nil, fmt.Errorf("seed.dishes row %d (%s): unknown category %q", i+1, d.Code, d.Category)
		}
		var stopped, signature *time.Time
		archived := false
		switch (i + 1) % 20 {
		case 0:
			archived = true
		case 5:
			until := baseDate.AddDate(0, 0, 7)
			stopped = &until
		case 10:
			until := baseDate
			stopped = &until
		case 15:
			since := baseDate.AddDate(0, 0, -30)
			signature = &since
		}
		var id int64
		if err := tx.GetContext(ctx, &id, `
 INSERT INTO dishes(category_id,name,portion_weight,price,created_at,is_archived,stopped_until,signature_since)
 VALUES ($1,$2,$3,$4,$5,$6,$7,$8) RETURNING id`, categoryID, d.Name, d.PortionWeight, d.Price, baseDate.AddDate(0, 0, -180), archived, stopped, signature); err != nil {
			return nil, fmt.Errorf("seed.dishes row %d (%s): %w", i+1, d.Code, err)
		}
		dishIDs[d.Code] = id
		ingredientIDs := make([]int64, len(d.Recipe))
		weights := make([]float64, len(d.Recipe))
		for j, item := range d.Recipe {
			ingredientID, ok := ids.ingredients[item.Ingredient]
			if !ok {
				return nil, fmt.Errorf("seed.dish_ingredients dish %s component %d: unknown ingredient %q", d.Code, j+1, item.Ingredient)
			}
			ingredientIDs[j] = ingredientID
			weights[j] = item.Weight
		}
		if _, err := tx.ExecContext(ctx, `
 INSERT INTO dish_ingredients(dish_id,ingredient_id,weight)
 SELECT $1, ingredient_id, weight FROM unnest($2::bigint[], $3::numeric[]) AS recipe(ingredient_id,weight)`, id, pq.Array(ingredientIDs), pq.Array(weights)); err != nil {
			return nil, fmt.Errorf("seed.dish_ingredients row %d (%s): %w", i+1, d.Code, err)
		}
	}
	return dishIDs, nil
}
