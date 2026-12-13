package handler

import (
	"context"
	"io"

	"project/internal/domain/entity"
	"project/internal/services/analytics"
)

type MenuService interface {
	Categories(context.Context) ([]entity.Category, error)
	Category(context.Context, int64) (entity.Category, error)
	Dishes(context.Context, entity.DishFilter) (entity.Page, error)
	Dish(context.Context, int64) (entity.Dish, error)
}

type AnalyticsService interface {
	GetDishViewsReport(context.Context, analytics.DishViewsInput) (entity.DishViewsReport, error)
	GetDishPopularityReport(context.Context, analytics.DishPopularityInput) ([]entity.DishPopularityItem, error)
	GetMenuCompositionReport(context.Context, entity.MenuCompositionFilter) ([]entity.MenuCompositionItem, error)
	GetAllergenPrevalenceReport(context.Context, entity.AllergenPrevalenceFilter) ([]entity.AllergenPrevalenceItem, error)
	GetIngredientUsageReport(context.Context, entity.IngredientUsageFilter) ([]entity.IngredientUsageItem, error)
	GetChangeHistoryReport(context.Context, analytics.ChangeHistoryInput) ([]entity.ChangeHistoryItem, error)
}

type ShowcaseService interface {
	SaveRestaurant(context.Context, entity.RestaurantInput) (int64, bool, error)
	Restaurant(context.Context) (entity.Restaurant, error)
	Home(context.Context) (entity.Home, error)
}

type AuthService interface {
	Login(context.Context, string, string) (string, error)
	Authenticate(context.Context, string) (entity.Admin, error)
	Logout(context.Context, string) error
}

type DishManagementService interface {
	ListDishes(context.Context, entity.DishFilter) (entity.Page, error)
	GetDish(context.Context, int64) (entity.Dish, error)
	SaveDish(context.Context, int64, int64, entity.Dish) (int64, error)
	SetDishState(context.Context, int64, int64, string, bool) error
	DeleteDish(context.Context, int64, int64) ([]string, error)
}

type CategoryService interface {
	Categories(context.Context, entity.CategoryFilter) (entity.CategoryPage, error)
	Category(context.Context, int64) (entity.Category, error)
	CreateCategory(context.Context, entity.CategoryInput) (entity.Category, error)
	UpdateCategory(context.Context, int64, entity.CategoryInput) (entity.Category, error)
	DeleteCategory(context.Context, int64) error
}

type AllergenService interface {
	ListAllergens(context.Context, entity.AllergenFilter) (entity.AllergenPage, error)
	GetAllergen(context.Context, int64) (entity.Allergen, error)
	CreateAllergen(context.Context, entity.AllergenInput) (entity.Allergen, error)
	UpdateAllergen(context.Context, int64, entity.AllergenInput) (entity.Allergen, error)
	DeleteAllergen(context.Context, int64) error
}

type IngredientService interface {
	ListIngredients(context.Context, entity.IngredientFilter) (entity.IngredientPage, error)
	GetIngredient(context.Context, int64) (entity.Ingredient, error)
	CreateIngredient(context.Context, entity.IngredientInput) (entity.Ingredient, error)
	UpdateIngredient(context.Context, int64, entity.IngredientInput) (entity.Ingredient, error)
	DeleteIngredient(context.Context, int64) error
}

type MediaService interface {
	Upload(context.Context, string, int64, []byte, int, bool, string) (entity.Photo, error)
	Open(context.Context, string, int64, bool) (io.ReadCloser, string, error)
	Delete(context.Context, string, int64) error
	Cleanup(context.Context, []string)
}

type PromotionService interface {
	ListPromotions(context.Context, entity.PromotionFilter) (entity.PromotionPage, error)
	GetPromotion(context.Context, int64) (entity.Promotion, error)
	SavePromotion(context.Context, int64, entity.PromotionInput) (entity.Promotion, error)
	DeletePromotion(context.Context, int64) error
}
