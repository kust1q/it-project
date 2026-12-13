package postgres

import (
	"context"
	"fmt"

	"github.com/jmoiron/sqlx"

	"project/internal/seed"
)

type seedCatalogIDs struct {
	categories  map[string]int64
	allergens   map[string]int64
	ingredients map[string]int64
}

func insertSeedCatalog(ctx context.Context, tx *sqlx.Tx, c seed.Catalog) (*seedCatalogIDs, error) {
	ids := &seedCatalogIDs{
		categories:  make(map[string]int64, len(c.Categories)),
		allergens:   make(map[string]int64, len(c.Allergens)),
		ingredients: make(map[string]int64, len(c.Ingredients)),
	}
	for i, v := range c.Categories {
		var id int64
		if err := tx.GetContext(ctx, &id, "INSERT INTO categories(name,position) VALUES ($1,$2) RETURNING id", v.Name, i+1); err != nil {
			return nil, fmt.Errorf("seed.categories row %d (%s): %w", i+1, v.Code, err)
		}
		ids.categories[v.Code] = id
	}
	for i, v := range c.Allergens {
		var id int64
		if err := tx.GetContext(ctx, &id, "INSERT INTO allergens(name) VALUES ($1) RETURNING id", v.Name); err != nil {
			return nil, fmt.Errorf("seed.allergens row %d (%s): %w", i+1, v.Code, err)
		}
		ids.allergens[v.Code] = id
	}
	for i, v := range c.Ingredients {
		var id int64
		if err := tx.GetContext(ctx, &id, `
 INSERT INTO ingredients(name,calories,protein,fat,carbohydrates)
 VALUES ($1,$2,$3,$4,$5) RETURNING id`, v.Name, v.Calories, v.Protein, v.Fat, v.Carbohydrates); err != nil {
			return nil, fmt.Errorf("seed.ingredients row %d (%s): %w", i+1, v.Code, err)
		}
		ids.ingredients[v.Code] = id
	}
	for i, v := range c.Ingredients {
		for _, code := range v.Allergens {
			allergenID, ok := ids.allergens[code]
			if !ok {
				return nil, fmt.Errorf("seed.ingredient_allergens ingredient %d (%s): unknown allergen %s", i+1, v.Code, code)
			}
			if _, err := tx.ExecContext(ctx, `
 INSERT INTO ingredient_allergens(ingredient_id,allergen_id)
 VALUES ($1,$2)`, ids.ingredients[v.Code], allergenID); err != nil {
				return nil, fmt.Errorf("seed.ingredient_allergens ingredient %d (%s), allergen %s: %w", i+1, v.Code, code, err)
			}
		}
	}
	return ids, nil
}
