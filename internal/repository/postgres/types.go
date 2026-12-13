package postgres

import (
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/lib/pq"
)

type PostgresRepository struct {
	db *sqlx.DB
}

type dishDayTxKey struct{}

type adminRow struct {
	ID           int64  `db:"id"`
	Login        string `db:"login"`
	PasswordHash string `db:"password_hash"`
	IsActive     bool   `db:"is_active"`
}

type categoryRow struct {
	ID       int64  `db:"id"`
	Name     string `db:"name"`
	Position int    `db:"position"`
}

type allergenRow struct {
	ID   int64  `db:"id"`
	Name string `db:"name"`
}

type dishRow struct {
	ID            int64    `db:"id"`
	Version       int64    `db:"version"`
	CategoryID    *int64   `db:"category_id"`
	Name          *string  `db:"name"`
	Description   *string  `db:"description"`
	PortionWeight *float64 `db:"portion_weight"`
	Price         *float64 `db:"price"`

	IsArchived     *bool      `db:"is_archived"`
	StoppedUntil   *time.Time `db:"stopped_until"`
	CreatedAt      *time.Time `db:"created_at"`
	SignatureSince *time.Time `db:"signature_since"`
}

type dishIngredientRow struct {
	DishID int64   `db:"dish_id"`
	ID     int64   `db:"id"`
	Name   string  `db:"name"`
	Weight float64 `db:"weight"`
}

type dishAllergenRow struct {
	DishID int64 `db:"dish_id"`
	allergenRow
}

type dishNutritionRow struct {
	DishID              int64    `db:"dish_id"`
	IsManual            bool     `db:"is_manual"`
	Calories            *float64 `db:"calories"`
	Protein             *float64 `db:"protein"`
	Fat                 *float64 `db:"fat"`
	Carbohydrates       *float64 `db:"carbohydrates"`
	ManualCalories      *float64 `db:"manual_calories"`
	ManualProtein       *float64 `db:"manual_protein"`
	ManualFat           *float64 `db:"manual_fat"`
	ManualCarbohydrates *float64 `db:"manual_carbohydrates"`
}

type photoRow struct {
	OwnerID   int64  `db:"owner_id"`
	ID        int64  `db:"id"`
	ObjectKey string `db:"object_key"`
	Position  int    `db:"position"`
	IsPrimary bool   `db:"is_primary"`
	Caption   string `db:"caption"`
}

type promotionRow struct {
	IsEnabled       bool      `db:"is_enabled"`
	StartsAt        time.Time `db:"starts_at"`
	EndsAt          time.Time `db:"ends_at"`
	DishID          int64     `db:"dish_id"`
	ID              int64     `db:"id"`
	Name            string    `db:"name"`
	DiscountPercent float64   `db:"discount_percent"`
}

type ingredientRow struct {
	ID            int64   `db:"id"`
	Name          string  `db:"name"`
	Calories      float64 `db:"calories"`
	Protein       float64 `db:"protein"`
	Fat           float64 `db:"fat"`
	Carbohydrates float64 `db:"carbohydrates"`
}

type ingredientAllergenRow struct {
	IngredientID int64 `db:"ingredient_id"`
	allergenRow
}

type restaurantRow struct {
	ID          int64  `db:"id"`
	Name        string `db:"name"`
	Description string `db:"description"`
	Address     string `db:"address"`
}

type contactRow struct {
	ID    int64  `db:"id"`
	Type  string `db:"type"`
	Value string `db:"value"`
}

type workingHoursRow struct {
	DayOfWeek int    `db:"day_of_week"`
	OpenTime  string `db:"open_time"`
	CloseTime string `db:"close_time"`
}

type dishDayRow struct {
	DishID     int64     `db:"dish_id"`
	SelectedAt time.Time `db:"selected_at"`
}

type dishViewStatsRow struct {
	DishID    int64     `db:"dish_id"`
	Count     int64     `db:"view_count"`
	LastID    int64     `db:"last_id"`
	FirstView time.Time `db:"first_view"`
	LastView  time.Time `db:"last_view"`
}

type photoOwnerRow struct {
	ObjectKey    string     `db:"object_key"`
	IsArchived   bool       `db:"is_archived"`
	StoppedUntil *time.Time `db:"stopped_until"`
}

type managedPromotionRow struct {
	promotionRow
	AppliesToAll bool          `db:"applies_to_all"`
	DishIDs      pq.Int64Array `db:"dish_ids"`
}

type ingredientUsageDishRow struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

type seedCatalogIDs struct {
	categories  map[string]int64
	allergens   map[string]int64
	ingredients map[string]int64
}

type SeedViewOptions struct {
	Seed      int64
	Count     int
	BatchSize int
}
