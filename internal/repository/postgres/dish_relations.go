package postgres

import (
	"context"
	"fmt"

	"github.com/jmoiron/sqlx"
	"github.com/lib/pq"

	"project/internal/domain/entity"
)

func (r *PostgresRepository) LoadDishRelations(ctx context.Context, dishes []entity.Dish, details bool) error {
	db := sqlx.QueryerContext(r.db)
	if len(dishes) == 0 {
		return nil
	}
	ids := make([]int64, 0, len(dishes))
	byID := make(map[int64]*entity.Dish, len(dishes))
	for i := range dishes {
		dish := &dishes[i]
		ids = append(ids, dish.ID)
		byID[dish.ID] = dish
		if details {
			ingredients, allergens := []entity.DishIngredient{}, []entity.Allergen{}
			dish.Ingredients, dish.Allergens = &ingredients, &allergens
		}
	}
	dishIDs := pq.Array(ids)
	var photos []photoRow
	if err := sqlx.SelectContext(ctx, db, &photos, `
  SELECT dish_id AS owner_id, id, object_key, position, is_primary
  FROM dish_photos WHERE dish_id = ANY($1) ORDER BY dish_id, position, id`, dishIDs); err != nil {
		return fmt.Errorf("postgres.LoadDishRelations.photos: %w", err)
	}
	for _, photo := range photos {
		dish := byID[photo.OwnerID]
		dish.Photos = append(dish.Photos, photo.toEntity())
	}
	if !details {
		return nil
	}

	var ingredients []dishIngredientRow
	if err := sqlx.SelectContext(ctx, db, &ingredients, `
  SELECT di.dish_id, i.id, i.name, di.weight
  FROM dish_ingredients di JOIN ingredients i ON i.id = di.ingredient_id
  WHERE di.dish_id = ANY($1) ORDER BY di.dish_id, i.name, i.id`, dishIDs); err != nil {
		return fmt.Errorf("postgres.LoadDishRelations.ingredients: %w", err)
	}
	for _, ingredient := range ingredients {
		dish := byID[ingredient.DishID]
		*dish.Ingredients = append(*dish.Ingredients, ingredient.toEntity())
	}

	var allergens []dishAllergenRow
	if err := sqlx.SelectContext(ctx, db, &allergens, `
  SELECT da.dish_id, a.id, a.name
  FROM dish_allergens_view da JOIN allergens a ON a.id = da.allergen_id
  WHERE da.dish_id = ANY($1) ORDER BY da.dish_id, a.name, a.id`, dishIDs); err != nil {
		return fmt.Errorf("postgres.LoadDishRelations.allergens: %w", err)
	}
	for _, allergen := range allergens {
		dish := byID[allergen.DishID]
		*dish.Allergens = append(*dish.Allergens, allergen.allergenRow.toEntity())
	}

	var nutrition []dishNutritionRow
	if err := sqlx.SelectContext(ctx, db, &nutrition, `
  SELECT n.dish_id, COALESCE(n.is_manual, false) AS is_manual, n.calories, n.protein, n.fat, n.carbohydrates,
         saved.calories AS manual_calories, saved.protein AS manual_protein,
         saved.fat AS manual_fat, saved.carbohydrates AS manual_carbohydrates
  FROM dish_nutrition_view n
  LEFT JOIN dish_nutrition saved ON saved.dish_id = n.dish_id
  WHERE n.dish_id = ANY($1)`, dishIDs); err != nil {
		return fmt.Errorf("postgres.LoadDishRelations.nutrition: %w", err)
	}
	for _, row := range nutrition {
		dish := byID[row.DishID]
		dish.Nutrition, dish.ManualNutrition = row.toEntity()
	}
	return nil
}

func (r *PostgresRepository) LoadDishPromotions(ctx context.Context, dishes []entity.Dish) error {
	if len(dishes) == 0 {
		return nil
	}
	ids := make([]int64, 0, len(dishes))
	byID := make(map[int64]*entity.Dish, len(dishes))
	for i := range dishes {
		dish := &dishes[i]
		ids = append(ids, dish.ID)
		byID[dish.ID] = dish
	}

	var promotions []promotionRow
	if err := r.db.SelectContext(ctx, &promotions, `
  SELECT d.id AS dish_id, p.id, p.name, p.discount_percent, p.is_enabled, p.starts_at, p.ends_at
  FROM dishes d JOIN promotions p
    ON p.applies_to_all OR EXISTS (SELECT 1 FROM promotion_dishes pd WHERE pd.dish_id = d.id AND pd.promotion_id = p.id)
  WHERE d.id = ANY($1) ORDER BY d.id, p.id`, pq.Array(ids)); err != nil {
		return fmt.Errorf("postgres.LoadDishPromotions.select: %w", err)
	}
	for _, promotion := range promotions {
		dish := byID[promotion.DishID]
		dish.Promotions = append(dish.Promotions, entity.Promotion{ID: promotion.ID, Name: promotion.Name, DiscountPercent: promotion.DiscountPercent, IsEnabled: promotion.IsEnabled, StartsAt: promotion.StartsAt, EndsAt: promotion.EndsAt})
	}
	return nil
}
