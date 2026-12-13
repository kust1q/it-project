package entity

import "time"

type Category struct {
	ID       int64
	Name     string
	Position int
}

type DishFilter struct {
	CategoryID   int64
	Status       string
	Search, Sort string
	Page, Limit  int
}

type Dish struct {
	ID              int64
	Version         int64
	CategoryID      *int64
	Name            *string
	Description     *string
	PortionWeight   *float64
	Price           *float64
	FinalPrice      float64
	IsSignature     *bool
	Photos          []Photo
	Ingredients     *[]DishIngredient
	Allergens       *[]Allergen
	Nutrition       *Nutrition
	ManualNutrition *Nutrition
	Promotions      []Promotion
	IsArchived      *bool
	StoppedUntil    *time.Time
	CreatedAt       *time.Time
	SignatureSince  *time.Time
}

type DishIngredient struct {
	Calories, Protein, Fat, Carbohydrates float64
	ID                                    int64
	Name                                  string
	Weight                                float64
}

type Nutrition struct {
	IsManual      bool
	Calories      *float64
	Protein       *float64
	Fat           *float64
	Carbohydrates *float64
}

type Page struct {
	Items []Dish
	Page  int
	Limit int
}

type Home struct {
	Restaurant      Restaurant
	DishOfDay       *Dish
	SignatureDishes []Dish
	NewDishes       []Dish
}

type Admin struct {
	ID           int64
	Login        string
	PasswordHash string
	IsActive     bool
}

type Photo struct {
	ID        int64
	ObjectKey string
	Position  int
	IsPrimary bool
	Caption   string
}

const MaxPhotoSize = 10 << 20

type CategoryFilter struct {
	Search, Sort string
	Page, Limit  int
}
type CategoryInput struct {
	Name     *string
	Position *int
}
type CategoryPage struct {
	Items []Category
	Page  int
	Limit int
}

type Allergen struct {
	ID   int64
	Name string
}

type AllergenInput struct {
	Name string
}

type AllergenFilter struct {
	Search string
	Sort   string
	Page   int
	Limit  int
}

type AllergenPage struct {
	Items []Allergen
	Page  int
	Limit int
}

type Ingredient struct {
	ID            int64
	Name          string
	Calories      float64
	Protein       float64
	Fat           float64
	Carbohydrates float64
	Allergens     []Allergen
}

type IngredientInput struct {
	Name          *string
	Calories      *float64
	Protein       *float64
	Fat           *float64
	Carbohydrates *float64
	AllergenIDs   *[]int64
}

type IngredientFilter struct {
	Search, Sort string
	Page, Limit  int
}

type IngredientPage struct {
	Items []Ingredient
	Page  int
	Limit int
}

type Promotion struct {
	IsEnabled        bool
	StartsAt, EndsAt time.Time
	ID               int64
	Name             string
	DiscountPercent  float64
	AppliesToAll     bool
	DishIDs          []int64
}

type Restaurant struct {
	ID          int64
	Name        string
	Description string
	Address     string
	Contacts    []Contact
	WorkingTime []WorkingHours
	Photos      []Photo
}

type RestaurantInput struct {
	Name        *string
	Description *string
	Address     *string
	Contacts    []ContactInput
	WorkingTime []WorkingHours
}

type ContactInput struct {
	Type  string
	Value string
}

type Contact struct {
	ID    int64
	Type  string
	Value string
}

type WorkingHours struct {
	DayOfWeek int
	OpenTime  string
	CloseTime string
}

type DishDaySelection struct {
	DishID     int64
	SelectedAt time.Time
}

type DishViewStats struct {
	DishID, Count, LastID int64
	FirstView, LastView   time.Time
}

type PhotoOwner struct {
	ObjectKey    string
	IsArchived   bool
	StoppedUntil *time.Time
}

type PromotionInput struct {
	Name                    string
	DiscountPercent         float64
	StartsAt, EndsAt        time.Time
	IsEnabled, AppliesToAll *bool
	DishIDs                 []int64
}
type PromotionFilter struct {
	Search, Sort string
	Page, Limit  int
}
type PromotionPage struct {
	Items       []Promotion
	Page, Limit int
}

type DishViewsFilter struct {
	From   time.Time
	To     time.Time
	Grain  string
	DishID *int64
}

type DishViewsPeriod struct {
	Start         time.Time
	End           time.Time
	Views         int64
	UniqueDishes  int64
	Change        *int64
	ChangePercent *float64
}

type DishViewsReport struct {
	Periods     []DishViewsPeriod
	RefreshedAt time.Time
}

type DishPopularityFilter struct {
	From             time.Time
	ToExclusive      time.Time
	CategoryID       *int64
	Status           string
	MinCategoryViews *int64
}

type DishPopularityItem struct {
	DishID           int64
	DishName         string
	CategoryID       *int64
	CategoryName     *string
	DishStatus       string
	Views            int64
	ViewSharePercent float64
	RankPosition     int64
	CategoryViews    *int64
}

type MenuCompositionFilter struct {
	CategoryID  *int64
	MinCalories *float64
	MaxCalories *float64
	AllergenID  *int64
	Status      string
}

type MenuCompositionItem struct {
	DishID        int64
	DishName      string
	CategoryID    int64
	CategoryName  string
	PortionWeight float64
	Calories      float64
	Protein       float64
	Fat           float64
	Carbohydrates float64
	IsManual      bool
	DishStatus    string
	Allergens     []Allergen
}

type AllergenPrevalenceFilter struct {
	CategoryID *int64
	AllergenID *int64
	Status     string
}

type AllergenPrevalenceItem struct {
	AllergenID       int64
	AllergenName     string
	IngredientCount  int64
	DishCount        int64
	MenuDishCount    int64
	DishSharePercent float64
}

type IngredientUsageFilter struct {
	CategoryID   *int64
	IngredientID *int64
	OnlyUnused   bool
}

type IngredientUsageDish struct {
	ID   int64
	Name string
}

type IngredientUsageItem struct {
	IngredientID   int64
	IngredientName string
	DishCount      int64
	Dishes         []IngredientUsageDish
}

type ChangeHistoryFilter struct {
	From        time.Time
	ToExclusive time.Time
	AdminID     *int64
	EntityType  string
	EntityID    *int64
	Operation   string
	Page        int
	Limit       int
}

type ChangeHistoryItem struct {
	AuditID    int64
	ChangedAt  time.Time
	AdminID    *int64
	AdminLogin *string
	EntityType string
	EntityID   int64
	Operation  string
	OldData    []byte
	NewData    []byte
}
