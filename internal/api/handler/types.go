package handler

import (
	"encoding/json"
	"log/slog"
	"time"

	"project/internal/config"
)

type Handler struct {
	deps   Dependencies
	logger *slog.Logger
	config config.AdminConfig
}

type Dependencies struct {
	Menu        MenuService
	Showcase    ShowcaseService
	Admin       AuthService
	Dishes      DishManagementService
	Categories  CategoryService
	Allergens   AllergenService
	Ingredients IngredientService
	Promotions  PromotionService
	Media       MediaService
	Analytics   AnalyticsService
}

type loginRequest struct {
	Login    string `json:"login" binding:"required"`
	Password string `json:"password" binding:"required"`
}

type dishRequest struct {
	CategoryID    *int64                   `json:"category_id"`
	Version       int64                    `json:"version"`
	Name          *string                  `json:"name"`
	Description   *string                  `json:"description"`
	PortionWeight *float64                 `json:"portion_weight"`
	Price         *float64                 `json:"price"`
	IsSignature   *bool                    `json:"is_signature"`
	Ingredients   *[]dishIngredientRequest `json:"ingredients"`
	Nutrition     *nutritionRequest        `json:"nutrition"`
}

type dishIngredientRequest struct {
	IngredientID int64   `json:"ingredient_id"`
	Weight       float64 `json:"weight"`
}

type managedDishResponse struct {
	dishResponse
	Version        int64      `json:"version"`
	StoppedUntil   *time.Time `json:"stopped_until"`
	SignatureSince *time.Time `json:"signature_since"`
}

type dishStateRequest struct {
	Enabled *bool `json:"enabled"`
}

type nutritionRequest struct {
	IsManual      *bool    `json:"is_manual"`
	Calories      *float64 `json:"calories"`
	Protein       *float64 `json:"protein"`
	Fat           *float64 `json:"fat"`
	Carbohydrates *float64 `json:"carbohydrates"`
}

type photoUpload struct {
	data     []byte
	position int
	primary  bool
	caption  string
}

type categoryResponse struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	Position int    `json:"position"`
}

type dishResponse struct {
	ID              int64                     `json:"id"`
	CategoryID      *int64                    `json:"category_id"`
	Name            *string                   `json:"name"`
	Description     *string                   `json:"description"`
	PortionWeight   *float64                  `json:"portion_weight"`
	Price           *float64                  `json:"price"`
	FinalPrice      float64                   `json:"final_price"`
	IsSignature     *bool                     `json:"is_signature"`
	Photos          []dishPhotoResponse       `json:"photos"`
	Ingredients     *[]dishIngredientResponse `json:"ingredients,omitempty"`
	Allergens       *[]allergenResponse       `json:"allergens,omitempty"`
	Nutrition       *nutritionResponse        `json:"nutrition,omitempty"`
	ManualNutrition *nutritionResponse        `json:"manual_nutrition,omitempty"`
	Promotions      []promotionResponse       `json:"promotions"`
	IsArchived      *bool                     `json:"is_archived,omitempty"`
	StoppedUntil    *time.Time                `json:"stopped_until,omitempty"`
	CreatedAt       *time.Time                `json:"created_at,omitempty"`
	SignatureSince  *time.Time                `json:"signature_since,omitempty"`
}

type dishIngredientResponse struct {
	ID     int64   `json:"id"`
	Name   string  `json:"name"`
	Weight float64 `json:"weight"`
}

type nutritionResponse struct {
	IsManual      bool     `json:"is_manual"`
	Calories      *float64 `json:"calories"`
	Protein       *float64 `json:"protein"`
	Fat           *float64 `json:"fat"`
	Carbohydrates *float64 `json:"carbohydrates"`
}

type dishPageResponse struct {
	Items []dishResponse `json:"items"`
	Page  int            `json:"page"`
	Limit int            `json:"limit"`
}

type homeResponse struct {
	Restaurant      restaurantResponse `json:"restaurant"`
	DishOfDay       *dishResponse      `json:"dish_of_day"`
	SignatureDishes []dishResponse     `json:"signature_dishes"`
	NewDishes       []dishResponse     `json:"new_dishes"`
}

type adminResponse struct {
	ID    int64  `json:"id"`
	Login string `json:"login"`
}

type photoResponse struct {
	ID        int64  `json:"id"`
	ObjectKey string `json:"object_key"`
	Position  int    `json:"position"`
	IsPrimary bool   `json:"is_primary,omitempty"`
	Caption   string `json:"caption,omitempty"`
	URL       string `json:"url"`
}

type categoryPageResponse struct {
	Items []categoryResponse `json:"items"`
	Page  int                `json:"page"`
	Limit int                `json:"limit"`
}

type allergenResponse struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

type allergenPageResponse struct {
	Items []allergenResponse `json:"items"`
	Page  int                `json:"page"`
	Limit int                `json:"limit"`
}

type ingredientResponse struct {
	ID            int64              `json:"id"`
	Name          string             `json:"name"`
	Calories      float64            `json:"calories"`
	Protein       float64            `json:"protein"`
	Fat           float64            `json:"fat"`
	Carbohydrates float64            `json:"carbohydrates"`
	Allergens     []allergenResponse `json:"allergens"`
}

type ingredientPageResponse struct {
	Items []ingredientResponse `json:"items"`
	Page  int                  `json:"page"`
	Limit int                  `json:"limit"`
}

type promotionResponse struct {
	ID              int64   `json:"id"`
	Name            string  `json:"name"`
	DiscountPercent float64 `json:"discount_percent"`
}

type restaurantRequest struct {
	Name        *string               `json:"name"`
	Description *string               `json:"description"`
	Address     *string               `json:"address"`
	Contacts    []contactRequest      `json:"contacts"`
	WorkingTime []workingHoursRequest `json:"working_time"`
}

type contactRequest struct {
	Type  string `json:"type"`
	Value string `json:"value"`
}

type workingHoursRequest struct {
	DayOfWeek int    `json:"day_of_week"`
	OpenTime  string `json:"open_time"`
	CloseTime string `json:"close_time"`
}

type restaurantResponse struct {
	ID          int64                     `json:"id"`
	Name        string                    `json:"name"`
	Description string                    `json:"description"`
	Address     string                    `json:"address"`
	Contacts    []contactResponse         `json:"contacts"`
	WorkingTime []workingHoursResponse    `json:"working_time"`
	Photos      []restaurantPhotoResponse `json:"photos"`
}

type contactResponse struct {
	ID    int64  `json:"id"`
	Type  string `json:"type"`
	Value string `json:"value"`
}

type workingHoursResponse struct {
	DayOfWeek int    `json:"day_of_week"`
	OpenTime  string `json:"open_time"`
	CloseTime string `json:"close_time"`
}

type categoryRequest struct {
	Name     *string `json:"name"`
	Position *int    `json:"position"`
}

type allergenRequest struct {
	Name string `json:"name"`
}

type ingredientRequest struct {
	Name          *string  `json:"name"`
	Calories      *float64 `json:"calories"`
	Protein       *float64 `json:"protein"`
	Fat           *float64 `json:"fat"`
	Carbohydrates *float64 `json:"carbohydrates"`
	AllergenIDs   *[]int64 `json:"allergen_ids"`
}

type dishPhotoResponse struct {
	ID        int64  `json:"id"`
	ObjectKey string `json:"object_key"`
	Position  int    `json:"position"`
	URL       string `json:"url"`
	IsPrimary bool   `json:"is_primary"`
}

type restaurantPhotoResponse struct {
	ID        int64  `json:"id"`
	ObjectKey string `json:"object_key"`
	Position  int    `json:"position"`
	URL       string `json:"url"`
	Caption   string `json:"caption"`
}

type managedDishPageResponse struct {
	Items []managedDishResponse `json:"items"`
	Page  int                   `json:"page"`
	Limit int                   `json:"limit"`
}

type promotionRequest struct {
	Name            string    `json:"name"`
	DiscountPercent float64   `json:"discount_percent"`
	StartsAt        time.Time `json:"starts_at"`
	EndsAt          time.Time `json:"ends_at"`
	IsEnabled       *bool     `json:"is_enabled"`
	AppliesToAll    *bool     `json:"applies_to_all"`
	DishIDs         []int64   `json:"dish_ids"`
}
type managedPromotionResponse struct {
	ID              int64     `json:"id"`
	Name            string    `json:"name"`
	DiscountPercent float64   `json:"discount_percent"`
	StartsAt        time.Time `json:"starts_at"`
	EndsAt          time.Time `json:"ends_at"`
	IsEnabled       bool      `json:"is_enabled"`
	AppliesToAll    bool      `json:"applies_to_all"`
	DishIDs         []int64   `json:"dish_ids"`
}
type promotionPageResponse struct {
	Items []managedPromotionResponse `json:"items"`
	Page  int                        `json:"page"`
	Limit int                        `json:"limit"`
}

type reportMetaResponse struct {
	RefreshedAt time.Time `json:"refreshed_at"`
}

type dishViewsPeriodResponse struct {
	PeriodStart        string   `json:"period_start"`
	PeriodEnd          string   `json:"period_end"`
	Views              int64    `json:"views"`
	UniqueDishes       int64    `json:"unique_dishes"`
	ViewsChange        *int64   `json:"views_change"`
	ViewsChangePercent *float64 `json:"views_change_percent"`
}

type dishViewsReportResponse struct {
	Meta    reportMetaResponse        `json:"meta"`
	Periods []dishViewsPeriodResponse `json:"periods"`
}

type dishPopularityItemResponse struct {
	DishID           int64   `json:"dish_id"`
	DishName         string  `json:"dish_name"`
	CategoryID       *int64  `json:"category_id"`
	CategoryName     *string `json:"category_name"`
	DishStatus       string  `json:"dish_status"`
	Views            int64   `json:"views"`
	ViewSharePercent float64 `json:"view_share_percent"`
	RankPosition     int64   `json:"rank_position"`
	CategoryViews    *int64  `json:"category_views,omitempty"`
}

type dishPopularityReportResponse struct {
	Items []dishPopularityItemResponse `json:"items"`
}

type menuCompositionItemResponse struct {
	DishID        int64              `json:"dish_id"`
	DishName      string             `json:"dish_name"`
	CategoryID    int64              `json:"category_id"`
	CategoryName  string             `json:"category_name"`
	PortionWeight float64            `json:"portion_weight"`
	Calories      float64            `json:"calories"`
	Protein       float64            `json:"protein"`
	Fat           float64            `json:"fat"`
	Carbohydrates float64            `json:"carbohydrates"`
	IsManual      bool               `json:"is_manual"`
	DishStatus    string             `json:"dish_status"`
	Allergens     []allergenResponse `json:"allergens"`
}

type menuCompositionReportResponse struct {
	Items []menuCompositionItemResponse `json:"items"`
}

type allergenPrevalenceItemResponse struct {
	AllergenID       int64   `json:"allergen_id"`
	AllergenName     string  `json:"allergen_name"`
	IngredientCount  int64   `json:"ingredient_count"`
	DishCount        int64   `json:"dish_count"`
	MenuDishCount    int64   `json:"menu_dish_count"`
	DishSharePercent float64 `json:"dish_share_percent"`
}

type allergenPrevalenceReportResponse struct {
	Items []allergenPrevalenceItemResponse `json:"items"`
}

type ingredientUsageDishResponse struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

type ingredientUsageItemResponse struct {
	IngredientID   int64                         `json:"ingredient_id"`
	IngredientName string                        `json:"ingredient_name"`
	DishCount      int64                         `json:"dish_count"`
	Dishes         []ingredientUsageDishResponse `json:"dishes"`
}

type ingredientUsageReportResponse struct {
	Items []ingredientUsageItemResponse `json:"items"`
}

type changeHistoryItemResponse struct {
	AuditID    int64           `json:"audit_id"`
	ChangedAt  time.Time       `json:"changed_at"`
	AdminID    *int64          `json:"admin_id"`
	AdminLogin *string         `json:"admin_login"`
	EntityType string          `json:"entity_type"`
	EntityID   int64           `json:"entity_id"`
	Operation  string          `json:"operation"`
	OldData    json.RawMessage `json:"old_data"`
	NewData    json.RawMessage `json:"new_data"`
}

type changeHistoryReportResponse struct {
	Items []changeHistoryItemResponse `json:"items"`
	Page  int                         `json:"page"`
	Limit int                         `json:"limit"`
}
