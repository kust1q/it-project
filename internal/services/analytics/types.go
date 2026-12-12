package analytics

type Service struct {
	repo Repository
}

type DishViewsInput struct {
	From   string
	To     string
	Grain  string
	DishID *int64
}

type DishPopularityInput struct {
	From             string
	To               string
	CategoryID       *int64
	Status           string
	MinCategoryViews *int64
}

type ChangeHistoryInput struct {
	From       string
	To         string
	AdminID    *int64
	EntityType string
	EntityID   *int64
	Operation  string
	Page       int
	Limit      int
}
