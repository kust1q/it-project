package main

import (
	"context"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"

	"project/internal/domain/entity"
	"project/internal/seed"
	"project/internal/services/dishrules"
)

func checkSeedDishes(t *testing.T, ctx context.Context, db *sqlx.DB, c seed.Catalog, baseDate time.Time) {
	t.Helper()
	var archived, stopped, boundary, signature int
	err := db.QueryRowContext(ctx, `SELECT count(*) FILTER(WHERE is_archived),
 count(*) FILTER(WHERE stopped_until>$1), count(*) FILTER(WHERE stopped_until=$1),
 count(*) FILTER(WHERE signature_since<=$1) FROM dishes`, baseDate).Scan(&archived, &stopped, &boundary, &signature)
	if err != nil || archived != 6 || stopped != 6 || boundary != 6 || signature != 6 {
		t.Fatalf("dish states %d/%d/%d/%d: %v", archived, stopped, boundary, signature, err)
	}

	categories := map[string]string{}
	for _, v := range c.Categories {
		categories[v.Code] = v.Name
	}
	ingredients := map[string]seed.Ingredient{}
	for _, v := range c.Ingredients {
		ingredients[v.Code] = v
	}
	for _, d := range c.Dishes {
		var id int64
		var got [4]float64
		err := db.QueryRowContext(ctx, `
 SELECT d.id,n.calories,n.protein,n.fat,n.carbohydrates
 FROM dishes d JOIN categories c ON c.id=d.category_id
 JOIN dish_nutrition_view n ON n.dish_id=d.id
 WHERE d.name=$1 AND c.name=$2 AND d.portion_weight=$3 AND d.price=$4
 AND d.version=1 AND n.is_manual=false`, d.Name, categories[d.Category], d.PortionWeight, d.Price).Scan(&id, &got[0], &got[1], &got[2], &got[3])
		if err != nil {
			t.Fatalf("dish %s: %v", d.Code, err)
		}
		var rows []struct {
			Name   string
			Weight float64
		}
		if err := db.SelectContext(ctx, &rows, `SELECT i.name,di.weight FROM dish_ingredients di
 JOIN ingredients i ON i.id=di.ingredient_id WHERE di.dish_id=$1`, id); err != nil {
			t.Fatal(err)
		}
		if len(rows) != len(d.Recipe) {
			t.Fatalf("dish %s: got %d components, want %d", d.Code, len(rows), len(d.Recipe))
		}
		weights := map[string]float64{}
		for _, row := range rows {
			weights[row.Name] = row.Weight
		}
		items := make([]entity.DishIngredient, 0, len(d.Recipe))
		for _, part := range d.Recipe {
			v := ingredients[part.Ingredient]
			if weights[v.Name] != part.Weight {
				t.Fatalf("dish %s: %s got %v g, want %v g", d.Code, v.Code, weights[v.Name], part.Weight)
			}
			items = append(items, entity.DishIngredient{Weight: part.Weight, Calories: v.Calories, Protein: v.Protein, Fat: v.Fat, Carbohydrates: v.Carbohydrates})
		}
		dish := entity.Dish{Ingredients: &items}
		dishrules.Nutrition(&dish)
		n := dish.Nutrition
		want := [4]float64{*n.Calories, *n.Protein, *n.Fat, *n.Carbohydrates}
		if got != want {
			t.Fatalf("dish %s: SQL nutrition %v, Go %v", d.Code, got, want)
		}
	}
}
