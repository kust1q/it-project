package analytics

func New(repo Repository) *Service {
	return &Service{repo: repo}
}
