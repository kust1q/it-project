package handler

import (
	"fmt"
	"time"

	"project/internal/domain/entity"
)

func managedDish(d entity.Dish) managedDishResponse {
	return managedDishResponse{
		dishResponse:   toDishResponse(d),
		Version:        d.Version,
		StoppedUntil:   d.StoppedUntil,
		SignatureSince: d.SignatureSince,
	}
}

func toManagedDishPageResponse(page entity.Page) managedDishPageResponse {
	return managedDishPageResponse{Items: convertSlice(page.Items, managedDish), Page: page.Page, Limit: page.Limit}
}

func (r dishRequest) dish() entity.Dish {
	dish := entity.Dish{
		CategoryID:    r.CategoryID,
		Name:          r.Name,
		Description:   r.Description,
		PortionWeight: r.PortionWeight,
		Price:         r.Price,
		IsSignature:   r.IsSignature,
		Nutrition:     r.Nutrition.nutrition(),
		Version:       r.Version,
	}
	if r.Ingredients != nil {
		ingredients := make([]entity.DishIngredient, 0, len(*r.Ingredients))
		for _, ingredient := range *r.Ingredients {
			ingredients = append(ingredients, entity.DishIngredient{ID: ingredient.IngredientID, Weight: ingredient.Weight})
		}
		dish.Ingredients = &ingredients
	}
	return dish
}

func (r *nutritionRequest) nutrition() *entity.Nutrition {
	if r == nil {
		return nil
	}
	return &entity.Nutrition{
		IsManual: *r.IsManual, Calories: r.Calories, Protein: r.Protein,
		Fat: r.Fat, Carbohydrates: r.Carbohydrates,
	}
}

func toCategoryResponse(value entity.Category) categoryResponse {
	return categoryResponse(value)
}

func toDishResponse(value entity.Dish) dishResponse {
	return dishResponse{
		ID:              value.ID,
		CategoryID:      value.CategoryID,
		Name:            value.Name,
		Description:     value.Description,
		PortionWeight:   value.PortionWeight,
		Price:           value.Price,
		FinalPrice:      value.FinalPrice,
		IsSignature:     value.IsSignature,
		Photos:          convertSlice(value.Photos, toDishPhotoResponse),
		Ingredients:     convertSlicePtr(value.Ingredients, toDishIngredientResponse),
		Allergens:       convertSlicePtr(value.Allergens, toAllergenResponse),
		Nutrition:       convertPtr(value.Nutrition, toNutritionResponse),
		ManualNutrition: convertPtr(value.ManualNutrition, toNutritionResponse),
		Promotions:      convertSlice(value.Promotions, toPromotionResponse),
		IsArchived:      value.IsArchived,
		StoppedUntil:    value.StoppedUntil,
		CreatedAt:       value.CreatedAt,
		SignatureSince:  value.SignatureSince,
	}
}

func toDishIngredientResponse(value entity.DishIngredient) dishIngredientResponse {
	return dishIngredientResponse{ID: value.ID, Name: value.Name, Weight: value.Weight}
}

func toNutritionResponse(value entity.Nutrition) nutritionResponse {
	return nutritionResponse(value)
}

func toDishPageResponse(value entity.Page) dishPageResponse {
	return dishPageResponse{
		Items: convertSlice(value.Items, toDishResponse),
		Page:  value.Page,
		Limit: value.Limit,
	}
}

func toHomeResponse(value entity.Home) homeResponse {
	return homeResponse{
		Restaurant:      toRestaurantResponse(value.Restaurant),
		DishOfDay:       convertPtr(value.DishOfDay, toDishResponse),
		SignatureDishes: convertSlice(value.SignatureDishes, toDishResponse),
		NewDishes:       convertSlice(value.NewDishes, toDishResponse),
	}
}

func toAdminResponse(value entity.Admin) adminResponse {
	return adminResponse{
		ID:    value.ID,
		Login: value.Login,
	}
}

func toPhotoResponse(kind string, photo entity.Photo) photoResponse {
	return photoResponse{ID: photo.ID, ObjectKey: photo.ObjectKey, Position: photo.Position,
		IsPrimary: photo.IsPrimary, Caption: photo.Caption, URL: photoURL(kind, photo.ID)}
}

func photoURL(kind string, id int64) string {
	return fmt.Sprintf("%s/photos/%s/%d", publicAPIPath, kind, id)
}

func toCategoryPageResponse(value entity.CategoryPage) categoryPageResponse {
	return categoryPageResponse{
		Items: convertSlice(value.Items, toCategoryResponse),
		Page:  value.Page,
		Limit: value.Limit,
	}
}

func toAllergenResponse(value entity.Allergen) allergenResponse {
	return allergenResponse(value)
}

func toAllergenPageResponse(value entity.AllergenPage) allergenPageResponse {
	return allergenPageResponse{
		Items: convertSlice(value.Items, toAllergenResponse),
		Page:  value.Page,
		Limit: value.Limit,
	}
}

func toIngredientResponse(value entity.Ingredient) ingredientResponse {
	return ingredientResponse{
		ID:            value.ID,
		Name:          value.Name,
		Calories:      value.Calories,
		Protein:       value.Protein,
		Fat:           value.Fat,
		Carbohydrates: value.Carbohydrates,
		Allergens:     convertSlice(value.Allergens, toAllergenResponse),
	}
}

func toIngredientPageResponse(value entity.IngredientPage) ingredientPageResponse {
	return ingredientPageResponse{
		Items: convertSlice(value.Items, toIngredientResponse),
		Page:  value.Page,
		Limit: value.Limit,
	}
}

func toPromotionResponse(value entity.Promotion) promotionResponse {
	return promotionResponse{ID: value.ID, Name: value.Name, DiscountPercent: value.DiscountPercent}
}

func (r restaurantRequest) toEntity() entity.RestaurantInput {
	in := entity.RestaurantInput{Name: r.Name, Description: r.Description, Address: r.Address}
	if r.Contacts != nil {
		in.Contacts = convertSlice(r.Contacts, func(c contactRequest) entity.ContactInput { return entity.ContactInput(c) })
	}
	if r.WorkingTime != nil {
		in.WorkingTime = convertSlice(r.WorkingTime, func(w workingHoursRequest) entity.WorkingHours { return entity.WorkingHours(w) })
	}
	return in
}

func toRestaurantResponse(value entity.Restaurant) restaurantResponse {
	return restaurantResponse{
		ID:          value.ID,
		Name:        value.Name,
		Description: value.Description,
		Address:     value.Address,
		Contacts:    convertSlice(value.Contacts, toContactResponse),
		WorkingTime: convertSlice(value.WorkingTime, toWorkingHoursResponse),
		Photos:      convertSlice(value.Photos, toRestaurantPhotoResponse),
	}
}

func toContactResponse(value entity.Contact) contactResponse {
	return contactResponse(value)
}

func toWorkingHoursResponse(value entity.WorkingHours) workingHoursResponse {
	return workingHoursResponse(value)
}

func (r categoryRequest) toEntity() entity.CategoryInput { return entity.CategoryInput(r) }

func (r allergenRequest) toEntity() entity.AllergenInput { return entity.AllergenInput(r) }

func (r ingredientRequest) toEntity() entity.IngredientInput { return entity.IngredientInput(r) }

func convertSlice[T, R any](values []T, convert func(T) R) []R {
	if values == nil {
		return nil
	}
	result := make([]R, len(values))
	for i, value := range values {
		result[i] = convert(value)
	}
	return result
}

func convertPtr[T, R any](value *T, convert func(T) R) *R {
	if value == nil {
		return nil
	}
	result := convert(*value)
	return &result
}

func convertSlicePtr[T, R any](values *[]T, convert func(T) R) *[]R {
	if values == nil {
		return nil
	}
	result := convertSlice(*values, convert)
	return &result
}

func toDishPhotoResponse(p entity.Photo) dishPhotoResponse {
	return dishPhotoResponse{ID: p.ID, ObjectKey: p.ObjectKey, Position: p.Position, URL: photoURL("dishes", p.ID), IsPrimary: p.IsPrimary}
}

func toRestaurantPhotoResponse(p entity.Photo) restaurantPhotoResponse {
	return restaurantPhotoResponse{ID: p.ID, ObjectKey: p.ObjectKey, Position: p.Position, URL: photoURL("restaurant", p.ID), Caption: p.Caption}
}

func (r promotionRequest) toEntity() entity.PromotionInput {
	return entity.PromotionInput{Name: r.Name, DiscountPercent: r.DiscountPercent, StartsAt: r.StartsAt, EndsAt: r.EndsAt, IsEnabled: r.IsEnabled, AppliesToAll: r.AppliesToAll, DishIDs: r.DishIDs}
}
func toManagedPromotionResponse(p entity.Promotion) managedPromotionResponse {
	return managedPromotionResponse{ID: p.ID, Name: p.Name, DiscountPercent: p.DiscountPercent, StartsAt: p.StartsAt, EndsAt: p.EndsAt, IsEnabled: p.IsEnabled, AppliesToAll: p.AppliesToAll, DishIDs: p.DishIDs}
}
func toPromotionPageResponse(p entity.PromotionPage) promotionPageResponse {
	return promotionPageResponse{Items: convertSlice(p.Items, toManagedPromotionResponse), Page: p.Page, Limit: p.Limit}
}

func toDishViewsReportResponse(report entity.DishViewsReport) dishViewsReportResponse {
	return dishViewsReportResponse{
		Meta: reportMetaResponse{RefreshedAt: report.RefreshedAt.UTC()},
		Periods: convertSlice(report.Periods, func(p entity.DishViewsPeriod) dishViewsPeriodResponse {
			return dishViewsPeriodResponse{
				PeriodStart:        p.Start.Format(time.DateOnly),
				PeriodEnd:          p.End.Format(time.DateOnly),
				Views:              p.Views,
				UniqueDishes:       p.UniqueDishes,
				ViewsChange:        p.Change,
				ViewsChangePercent: p.ChangePercent,
			}
		}),
	}
}

func toDishPopularityItemResponse(
	item entity.DishPopularityItem,
) dishPopularityItemResponse {
	return dishPopularityItemResponse{
		DishID:           item.DishID,
		DishName:         item.DishName,
		CategoryID:       item.CategoryID,
		CategoryName:     item.CategoryName,
		DishStatus:       item.DishStatus,
		Views:            item.Views,
		ViewSharePercent: item.ViewSharePercent,
		RankPosition:     item.RankPosition,
		CategoryViews:    item.CategoryViews,
	}
}

func toDishPopularityReportResponse(
	items []entity.DishPopularityItem,
) dishPopularityReportResponse {
	return dishPopularityReportResponse{
		Items: convertSlice(items, toDishPopularityItemResponse),
	}
}

func toMenuCompositionItemResponse(
	item entity.MenuCompositionItem,
) menuCompositionItemResponse {
	return menuCompositionItemResponse{
		DishID:        item.DishID,
		DishName:      item.DishName,
		CategoryID:    item.CategoryID,
		CategoryName:  item.CategoryName,
		PortionWeight: item.PortionWeight,
		Calories:      item.Calories,
		Protein:       item.Protein,
		Fat:           item.Fat,
		Carbohydrates: item.Carbohydrates,
		IsManual:      item.IsManual,
		DishStatus:    item.DishStatus,
		Allergens:     convertSlice(item.Allergens, toAllergenResponse),
	}
}

func toMenuCompositionReportResponse(
	items []entity.MenuCompositionItem,
) menuCompositionReportResponse {
	return menuCompositionReportResponse{
		Items: convertSlice(items, toMenuCompositionItemResponse),
	}
}

func toAllergenPrevalenceItemResponse(
	item entity.AllergenPrevalenceItem,
) allergenPrevalenceItemResponse {
	return allergenPrevalenceItemResponse{
		AllergenID:       item.AllergenID,
		AllergenName:     item.AllergenName,
		IngredientCount:  item.IngredientCount,
		DishCount:        item.DishCount,
		MenuDishCount:    item.MenuDishCount,
		DishSharePercent: item.DishSharePercent,
	}
}

func toAllergenPrevalenceReportResponse(
	items []entity.AllergenPrevalenceItem,
) allergenPrevalenceReportResponse {
	return allergenPrevalenceReportResponse{
		Items: convertSlice(items, toAllergenPrevalenceItemResponse),
	}
}

func toIngredientUsageDishResponse(
	dish entity.IngredientUsageDish,
) ingredientUsageDishResponse {
	return ingredientUsageDishResponse{
		ID:   dish.ID,
		Name: dish.Name,
	}
}

func toIngredientUsageItemResponse(
	item entity.IngredientUsageItem,
) ingredientUsageItemResponse {
	return ingredientUsageItemResponse{
		IngredientID:   item.IngredientID,
		IngredientName: item.IngredientName,
		DishCount:      item.DishCount,
		Dishes:         convertSlice(item.Dishes, toIngredientUsageDishResponse),
	}
}

func toIngredientUsageReportResponse(
	items []entity.IngredientUsageItem,
) ingredientUsageReportResponse {
	return ingredientUsageReportResponse{
		Items: convertSlice(items, toIngredientUsageItemResponse),
	}
}

func toChangeHistoryItemResponse(
	item entity.ChangeHistoryItem,
) changeHistoryItemResponse {
	return changeHistoryItemResponse{
		AuditID:    item.AuditID,
		ChangedAt:  item.ChangedAt.UTC(),
		AdminID:    item.AdminID,
		AdminLogin: item.AdminLogin,
		EntityType: item.EntityType,
		EntityID:   item.EntityID,
		Operation:  item.Operation,
		OldData:    item.OldData,
		NewData:    item.NewData,
	}
}

func toChangeHistoryReportResponse(
	items []entity.ChangeHistoryItem,
	page, limit int,
) changeHistoryReportResponse {
	return changeHistoryReportResponse{
		Items: convertSlice(items, toChangeHistoryItemResponse),
		Page:  page,
		Limit: limit,
	}
}
