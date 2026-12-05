package entity

type Ingredient struct {
	ID            int64      `json:"id"`
	Name          string     `json:"name"`
	Calories      float64    `json:"calories"`
	Protein       float64    `json:"protein"`
	Fat           float64    `json:"fat"`
	Carbohydrates float64    `json:"carbohydrates"`
	Allergens     []Allergen `json:"allergens"`
}

type IngredientInput struct {
	Name          *string  `json:"name"`
	Calories      *float64 `json:"calories"`
	Protein       *float64 `json:"protein"`
	Fat           *float64 `json:"fat"`
	Carbohydrates *float64 `json:"carbohydrates"`
	AllergenIDs   *[]int64 `json:"allergen_ids"`
}

type IngredientFilter struct {
	Search, Sort string
	Page, Limit  int
}

type IngredientPage struct {
	Items []Ingredient `json:"items"`
	Page  int          `json:"page"`
	Limit int          `json:"limit"`
}
