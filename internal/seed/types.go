package seed

import "time"

type Catalog struct {
	Categories  []Category
	Allergens   []Allergen
	Ingredients []Ingredient
	Dishes      []Dish
}

type Category struct {
	Code string `json:"code"`
	Name string `json:"name"`
}

type Allergen struct {
	Code string `json:"code"`
	Name string `json:"name"`
}

// Ingredient values are per 100 grams.
type Ingredient struct {
	Code          string   `json:"code"`
	Name          string   `json:"name"`
	Calories      float64  `json:"calories"`
	Protein       float64  `json:"protein"`
	Fat           float64  `json:"fat"`
	Carbohydrates float64  `json:"carbohydrates"`
	Allergens     []string `json:"allergens"`
}

type Dish struct {
	Code          string       `json:"code"`
	Name          string       `json:"name"`
	Category      string       `json:"category"`
	Price         float64      `json:"price"`
	PortionWeight float64      `json:"portion_weight"`
	Recipe        []RecipeItem `json:"recipe"`
}

type RecipeItem struct {
	Ingredient string  `json:"ingredient"`
	Weight     float64 `json:"weight"`
}

type Promotion struct {
	Name             string
	DiscountPercent  float64
	StartsAt, EndsAt time.Time
	Enabled, All     bool
	DishCodes        []string
}

type View struct {
	DishID   int64
	ViewedAt time.Time
}
