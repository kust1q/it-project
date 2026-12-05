package handler

import (
	"log/slog"
	"time"

	"project/internal/domain/entity"
	"project/internal/services/media"
)

type Handler struct {
	dishService       DishManagementService
	allergenService   AllergenAdminService
	ingredientService IngredientAdminService
	media             *media.Service
	menu              MenuService
	showcase          ShowcaseService
	admin             AdminService
	logger            *slog.Logger
	sessionTTL        time.Duration
	cookieSecure      bool
}

type loginRequest struct {
	Login    string `json:"login" binding:"required"`
	Password string `json:"password" binding:"required"`
}

type dishRequest struct {
	CategoryID    *int64                   `json:"category_id"`
	Name          *string                  `json:"name"`
	Description   *string                  `json:"description"`
	PortionWeight *float64                 `json:"portion_weight"`
	Price         *float64                 `json:"price"`
	IsSignature   *bool                    `json:"is_signature"`
	Ingredients   *[]dishIngredientRequest `json:"ingredients"`
	Nutrition     *entity.Nutrition        `json:"nutrition"`
}

type dishIngredientRequest struct {
	IngredientID int64   `json:"ingredient_id"`
	Weight       float64 `json:"weight"`
}

type managedDishResponse struct {
	entity.Dish
	StoppedUntil   *time.Time `json:"stopped_until"`
	SignatureSince *time.Time `json:"signature_since"`
}

type dishStateRequest struct {
	Enabled *bool `json:"enabled"`
}
