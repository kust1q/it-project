package entity

type CategoryFilter struct {
	Search, Sort string
	Page, Limit  int
}
type CategoryInput struct {
	Name     *string `json:"name"`
	Position *int    `json:"position"`
}
type CategoryPage struct {
	Items []Category `json:"items"`
	Page  int        `json:"page"`
	Limit int        `json:"limit"`
}
