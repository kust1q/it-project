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
