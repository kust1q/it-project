package admin

import (
	"context"
	"fmt"
	"strings"

	"project/internal/domain/entity"
	"project/internal/domain/errs"
)

func (s *Service) SetDishRepository(repo DishRepository) { s.dishes = repo }

func (s *Service) ListDishes(ctx context.Context, f entity.DishFilter) (entity.Page, error) {
	page, err := s.dishes.ListDishes(ctx, f)
	if err != nil {
		return page, fmt.Errorf("admin.ListDishes.list: %w", err)
	}
	return page, nil
}

func (s *Service) GetDish(ctx context.Context, id int64) (entity.Dish, error) {
	d, err := s.dishes.GetDish(ctx, id)
	if err != nil {
		return entity.Dish{}, fmt.Errorf("admin.GetDish.get: %w", err)
	}
	return d, nil
}

func (s *Service) SaveDish(ctx context.Context, adminID, id int64, d entity.Dish) (int64, error) {
	if id == 0 && (d.CategoryID == nil || d.Name == nil || d.PortionWeight == nil || d.Price == nil) {
		return 0, fmt.Errorf("admin.SaveDish.required: %w", errs.ErrInvalid)
	}
	if (d.CategoryID != nil && *d.CategoryID <= 0) || (d.Name != nil && strings.TrimSpace(*d.Name) == "") || (d.PortionWeight != nil && *d.PortionWeight <= 0) || (d.Price != nil && *d.Price <= 0) {
		return 0, fmt.Errorf("admin.SaveDish.validate: %w", errs.ErrInvalid)
	}
	if err := validateDishIngredients(d.Ingredients); err != nil {
		return 0, fmt.Errorf("admin.SaveDish.ingredients: %w", err)
	}
	if d.Nutrition != nil {
		n := d.Nutrition
		vals := []*float64{n.Calories, n.Protein, n.Fat, n.Carbohydrates}
		for _, v := range vals {
			if (n.IsManual && v == nil) || (v != nil && *v < 0) {
				return 0, fmt.Errorf("admin.SaveDish.nutrition: %w", errs.ErrInvalid)
			}
		}
		if !n.IsManual {
			for _, v := range vals {
				if v != nil {
					return 0, fmt.Errorf("admin.SaveDish.nutrition: %w", errs.ErrInvalid)
				}
			}
		}
	}
	result, err := s.dishes.SaveDish(ctx, adminID, id, d)
	if err != nil {
		return 0, fmt.Errorf("admin.SaveDish.save: %w", err)
	}
	return result, nil
}

func (s *Service) SetDishState(ctx context.Context, adminID, id int64, state string, value bool) error {
	if err := s.dishes.SetDishState(ctx, adminID, id, state, value); err != nil {
		return fmt.Errorf("admin.SetDishState.update: %w", err)
	}
	return nil
}

func (s *Service) DeleteDish(ctx context.Context, adminID, id int64) ([]string, error) {
	keys, err := s.dishes.DeleteDish(ctx, adminID, id)
	if err != nil {
		return nil, fmt.Errorf("admin.DeleteDish.delete: %w", err)
	}
	return keys, nil
}

func validateDishIngredients(ingredients *[]entity.DishIngredient) error {
	if ingredients == nil {
		return nil
	}
	seen := make(map[int64]struct{}, len(*ingredients))
	for _, ingredient := range *ingredients {
		if ingredient.ID <= 0 || ingredient.Weight <= 0 || !validNumeric10_2(ingredient.Weight) {
			return errs.ErrInvalid
		}
		if _, ok := seen[ingredient.ID]; ok {
			return errs.ErrInvalid
		}
		seen[ingredient.ID] = struct{}{}
	}
	return nil
}
