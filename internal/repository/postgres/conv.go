package postgres

import "project/internal/domain/entity"

func (r adminRow) toEntity() entity.Admin               { return entity.Admin(r) }
func (r categoryRow) toEntity() entity.Category         { return entity.Category(r) }
func (r allergenRow) toEntity() entity.Allergen         { return entity.Allergen(r) }
func (r contactRow) toEntity() entity.Contact           { return entity.Contact(r) }
func (r workingHoursRow) toEntity() entity.WorkingHours { return entity.WorkingHours(r) }

func (r dishRow) toEntity() entity.Dish {
	signature := r.SignatureSince != nil
	return entity.Dish{
		ID: r.ID, CategoryID: r.CategoryID, Name: r.Name, Description: r.Description,
		PortionWeight: r.PortionWeight, Price: r.Price,
		IsSignature: &signature, IsArchived: r.IsArchived, StoppedUntil: r.StoppedUntil,
		CreatedAt: r.CreatedAt, SignatureSince: r.SignatureSince,
		Photos: []entity.Photo{}, Promotions: []entity.Promotion{},
		Version: r.Version,
	}
}

func (r photoRow) toEntity() entity.Photo {
	return entity.Photo{ID: r.ID, ObjectKey: r.ObjectKey, Position: r.Position, IsPrimary: r.IsPrimary, Caption: r.Caption}
}

func (r dishIngredientRow) toEntity() entity.DishIngredient {
	return entity.DishIngredient{ID: r.ID, Name: r.Name, Weight: r.Weight}
}

func (r dishNutritionRow) toEntity() (*entity.Nutrition, *entity.Nutrition) {
	nutrition := &entity.Nutrition{IsManual: r.IsManual, Calories: r.Calories, Protein: r.Protein, Fat: r.Fat, Carbohydrates: r.Carbohydrates}
	if r.ManualCalories == nil {
		return nutrition, nil
	}
	manual := &entity.Nutrition{IsManual: true, Calories: r.ManualCalories, Protein: r.ManualProtein, Fat: r.ManualFat, Carbohydrates: r.ManualCarbohydrates}
	return nutrition, manual
}

func (r ingredientRow) toEntity() entity.Ingredient {
	return entity.Ingredient{ID: r.ID, Name: r.Name, Calories: r.Calories, Protein: r.Protein, Fat: r.Fat, Carbohydrates: r.Carbohydrates, Allergens: []entity.Allergen{}}
}

func convertSlice[T, R any](values []T, convert func(T) R) []R {
	result := make([]R, len(values))
	for i, value := range values {
		result[i] = convert(value)
	}
	return result
}

func (r dishViewStatsRow) toEntity() entity.DishViewStats {
	return entity.DishViewStats{
		DishID: r.DishID, Count: r.Count, LastID: r.LastID, FirstView: r.FirstView, LastView: r.LastView,
	}
}

func (r managedPromotionRow) toEntity() entity.Promotion {
	ids := make([]int64, len(r.DishIDs))
	copy(ids, r.DishIDs)
	return entity.Promotion{ID: r.ID, Name: r.Name, DiscountPercent: r.DiscountPercent, StartsAt: r.StartsAt, EndsAt: r.EndsAt, IsEnabled: r.IsEnabled, AppliesToAll: r.AppliesToAll, DishIDs: ids}
}

func (r ingredientUsageDishRow) toEntity() entity.IngredientUsageDish {
	return entity.IngredientUsageDish{
		ID:   r.ID,
		Name: r.Name,
	}
}
