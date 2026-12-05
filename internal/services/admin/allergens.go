package admin

import (
	"context"
	"strings"

	"project/internal/domain/entity"
	"project/internal/domain/errs"
)

const (
	maxAllergenPage  = 1_000_000
	maxAllergenLimit = 100
)

type AllergenRepository interface {
	Allergens(context.Context, entity.AllergenFilter) ([]entity.Allergen, error)
	Allergen(context.Context, int64) (entity.Allergen, error)
	CreateAllergen(context.Context, entity.AllergenInput) (entity.Allergen, error)
	UpdateAllergen(context.Context, int64, entity.AllergenInput) (entity.Allergen, error)
	DeleteAllergen(context.Context, int64) error
}

type AllergenService struct {
	repo AllergenRepository
}

func NewAllergenService(repo AllergenRepository) *AllergenService {
	return &AllergenService{repo: repo}
}

func validateAllergen(in *entity.AllergenInput) error {
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" || strings.ContainsRune(in.Name, 0) {
		return errs.ErrInvalid
	}
	return nil
}

func validateAllergenFilter(f entity.AllergenFilter) error {
	if f.Page < 1 || f.Page > maxAllergenPage ||
		f.Limit < 1 || f.Limit > maxAllergenLimit {
		return errs.ErrInvalid
	}
	switch f.Sort {
	case "", "name", "-name":
	default:
		return errs.ErrInvalid
	}
	if strings.ContainsRune(f.Search, 0) {
		return errs.ErrInvalid
	}
	return nil
}

func (s *AllergenService) Allergens(
	ctx context.Context,
	f entity.AllergenFilter,
) (entity.AllergenPage, error) {
	if err := validateAllergenFilter(f); err != nil {
		return entity.AllergenPage{}, err
	}
	items, err := s.repo.Allergens(ctx, f)
	if err != nil {
		return entity.AllergenPage{}, err
	}
	return entity.AllergenPage{Items: items, Page: f.Page, Limit: f.Limit}, nil
}

func (s *AllergenService) Allergen(ctx context.Context, id int64) (entity.Allergen, error) {
	if id <= 0 {
		return entity.Allergen{}, errs.ErrInvalid
	}
	return s.repo.Allergen(ctx, id)
}

func (s *AllergenService) CreateAllergen(
	ctx context.Context,
	in entity.AllergenInput,
) (entity.Allergen, error) {
	if err := validateAllergen(&in); err != nil {
		return entity.Allergen{}, err
	}
	return s.repo.CreateAllergen(ctx, in)
}

func (s *AllergenService) UpdateAllergen(
	ctx context.Context,
	id int64,
	in entity.AllergenInput,
) (entity.Allergen, error) {
	if id <= 0 {
		return entity.Allergen{}, errs.ErrInvalid
	}
	if err := validateAllergen(&in); err != nil {
		return entity.Allergen{}, err
	}
	return s.repo.UpdateAllergen(ctx, id, in)
}

func (s *AllergenService) DeleteAllergen(ctx context.Context, id int64) error {
	if id <= 0 {
		return errs.ErrInvalid
	}
	return s.repo.DeleteAllergen(ctx, id)
}
