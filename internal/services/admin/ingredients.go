package admin

import (
	"context"
	"math"
	"strings"

	"project/internal/domain/entity"
	"project/internal/domain/errs"
)

const (
	maxIngredientPage  = 1_000_000
	maxIngredientLimit = 100
	maxNumeric10_2     = 99_999_999.99
)

type IngredientRepository interface {
	Ingredients(context.Context, entity.IngredientFilter) ([]entity.Ingredient, error)
	Ingredient(context.Context, int64) (entity.Ingredient, error)
	CreateIngredient(context.Context, entity.IngredientInput) (entity.Ingredient, error)
	UpdateIngredient(context.Context, int64, entity.IngredientInput) (entity.Ingredient, error)
	DeleteIngredient(context.Context, int64) error
}

type IngredientService struct{ repo IngredientRepository }

func NewIngredientService(repo IngredientRepository) *IngredientService {
	return &IngredientService{repo: repo}
}

func validNumeric10_2(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v >= 0 && v <= maxNumeric10_2 &&
		math.Abs(v*100-math.Round(v*100)) <= 0.000002
}

func validateIngredient(in *entity.IngredientInput, create bool) error {
	if in.Name != nil {
		name := strings.TrimSpace(*in.Name)
		if name == "" || strings.ContainsRune(name, 0) {
			return errs.ErrInvalid
		}
		in.Name = &name
	} else if create {
		return errs.ErrInvalid
	}
	values := []*float64{in.Calories, in.Protein, in.Fat, in.Carbohydrates}
	if !create && in.Name == nil && in.AllergenIDs == nil &&
		in.Calories == nil && in.Protein == nil && in.Fat == nil && in.Carbohydrates == nil {
		return errs.ErrInvalid
	}
	for _, v := range values {
		if v == nil {
			if create {
				return errs.ErrInvalid
			}
			continue
		}
		if !validNumeric10_2(*v) {
			return errs.ErrInvalid
		}
	}
	if in.AllergenIDs != nil {
		seen := make(map[int64]struct{}, len(*in.AllergenIDs))
		for _, id := range *in.AllergenIDs {
			if id <= 0 {
				return errs.ErrInvalid
			}
			if _, ok := seen[id]; ok {
				return errs.ErrInvalid
			}
			seen[id] = struct{}{}
		}
	}
	return nil
}

func validateIngredientFilter(f entity.IngredientFilter) error {
	if f.Page < 1 || f.Page > maxIngredientPage ||
		f.Limit < 1 || f.Limit > maxIngredientLimit || strings.ContainsRune(f.Search, 0) {
		return errs.ErrInvalid
	}
	switch f.Sort {
	case "", "name", "-name", "calories", "-calories":
		return nil
	default:
		return errs.ErrInvalid
	}
}

func (s *IngredientService) Ingredients(ctx context.Context, f entity.IngredientFilter) (entity.IngredientPage, error) {
	if err := validateIngredientFilter(f); err != nil {
		return entity.IngredientPage{}, err
	}
	items, err := s.repo.Ingredients(ctx, f)
	if err != nil {
		return entity.IngredientPage{}, err
	}
	return entity.IngredientPage{Items: items, Page: f.Page, Limit: f.Limit}, nil
}

func (s *IngredientService) Ingredient(ctx context.Context, id int64) (entity.Ingredient, error) {
	if id <= 0 {
		return entity.Ingredient{}, errs.ErrInvalid
	}
	return s.repo.Ingredient(ctx, id)
}

func (s *IngredientService) CreateIngredient(
	ctx context.Context,
	in entity.IngredientInput,
) (entity.Ingredient, error) {
	if err := validateIngredient(&in, true); err != nil {
		return entity.Ingredient{}, err
	}
	return s.repo.CreateIngredient(ctx, in)
}

func (s *IngredientService) UpdateIngredient(
	ctx context.Context,
	id int64,
	in entity.IngredientInput,
) (entity.Ingredient, error) {
	if id <= 0 {
		return entity.Ingredient{}, errs.ErrInvalid
	}
	if err := validateIngredient(&in, false); err != nil {
		return entity.Ingredient{}, err
	}
	return s.repo.UpdateIngredient(ctx, id, in)
}

func (s *IngredientService) DeleteIngredient(ctx context.Context, id int64) error {
	if id <= 0 {
		return errs.ErrInvalid
	}
	return s.repo.DeleteIngredient(ctx, id)
}
