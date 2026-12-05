package entity

type Allergen struct {
	ID   int64  `db:"id" json:"id"`
	Name string `db:"name" json:"name"`
}

type AllergenInput struct {
	Name string `json:"name"`
}

type AllergenFilter struct {
	Search string
	Sort   string
	Page   int
	Limit  int
}

type AllergenPage struct {
	Items []Allergen `json:"items"`
	Page  int        `json:"page"`
	Limit int        `json:"limit"`
}
