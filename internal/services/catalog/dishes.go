package catalog

import (
	"context"
	"fmt"
	"project/internal/services/dishrules"
	"slices"
	"strings"
	"time"

	"project/internal/domain/entity"
	"project/internal/domain/errs"
)

func (s *Service) ListDishes(ctx context.Context, f entity.DishFilter) (entity.Page, error) {
	if !entity.IsValidPagination(f.Page, f.Limit) {
		return entity.Page{}, fmt.Errorf("catalog.ListDishes.pagination: %w", errs.ErrInvalid)
	}
	now := time.Now()
	dishes, err := s.repo.ListDishes(ctx, f.CategoryID, strings.TrimSpace(f.Search))
	if err != nil {
		return entity.Page{}, fmt.Errorf("catalog.ListDishes.list: %w", err)
	}
	dishes = slices.DeleteFunc(dishes, func(d entity.Dish) bool {
		archived := d.IsArchived != nil && *d.IsArchived
		switch f.Status {
		case "stopped":
			return archived || !dishrules.Stopped(d, now)
		case "archived":
			return !archived
		case "active":
			return !dishrules.Visible(d, now)
		default:
			return false
		}
	})
	dishes = dishrules.Page(dishes, f, false)
	if err := s.repo.LoadDishPromotions(ctx, dishes); err != nil {
		return entity.Page{}, fmt.Errorf("catalog.ListDishes.promotions: %w", err)
	}
	if err := s.repo.LoadDishRelations(ctx, dishes, true); err != nil {
		return entity.Page{}, fmt.Errorf("catalog.ListDishes.details: %w", err)
	}
	for i := range dishes {
		dishrules.Price(&dishes[i], now)
	}
	return entity.Page{Items: dishes, Page: f.Page, Limit: f.Limit}, nil
}

func (s *Service) GetDish(ctx context.Context, id int64) (entity.Dish, error) {
	dish, err := s.repo.GetDish(ctx, id)
	if err != nil {
		return entity.Dish{}, fmt.Errorf("catalog.GetDish.get: %w", err)
	}
	dishes := []entity.Dish{dish}
	if err := s.repo.LoadDishPromotions(ctx, dishes); err != nil {
		return entity.Dish{}, fmt.Errorf("catalog.GetDish.promotions: %w", err)
	}
	if err := s.repo.LoadDishRelations(ctx, dishes, true); err != nil {
		return entity.Dish{}, fmt.Errorf("catalog.GetDish.details: %w", err)
	}
	dishrules.Price(&dishes[0], time.Now())
	return dishes[0], nil
}

func (s *Service) SaveDish(ctx context.Context, adminID, id int64, d entity.Dish) (int64, error) {
	if id != 0 && d.Version < 1 {
		return 0, fmt.Errorf("catalog.SaveDish.version: %w", errs.ErrInvalid)
	}
	if id == 0 && (d.CategoryID == nil || d.Name == nil || d.PortionWeight == nil || d.Price == nil) {
		return 0, fmt.Errorf("catalog.SaveDish.required: %w", errs.ErrInvalid)
	}
	if (d.CategoryID != nil && *d.CategoryID <= 0) || (d.Name != nil && strings.TrimSpace(*d.Name) == "") || (d.PortionWeight != nil && *d.PortionWeight <= 0) || (d.Price != nil && *d.Price <= 0) {
		return 0, fmt.Errorf("catalog.SaveDish.validate: %w", errs.ErrInvalid)
	}
	if err := validateDishIngredients(d.Ingredients); err != nil {
		return 0, fmt.Errorf("catalog.SaveDish.ingredients: %w", err)
	}
	if err := validateDishNutrition(d.Nutrition); err != nil {
		return 0, fmt.Errorf("catalog.SaveDish.nutrition: %w", err)
	}
	if id == 0 && d.Name != nil {
		name := strings.TrimSpace(*d.Name)
		d.Name = &name
	}
	if d.IsSignature != nil && *d.IsSignature {
		now := time.Now()
		d.SignatureSince = &now
	}
	if id == 0 {
		result, err := s.repo.CreateDish(ctx, adminID, d)
		if err != nil {
			return 0, fmt.Errorf("catalog.SaveDish.create: %w", err)
		}
		return result, nil
	}
	result, err := s.repo.UpdateDish(ctx, adminID, id, d)
	if err != nil {
		return 0, fmt.Errorf("catalog.SaveDish.update: %w", err)
	}
	return result, nil
}

func (s *Service) SetDishState(ctx context.Context, adminID, id int64, state string, value bool) error {
	var archived *bool
	var stoppedUntil *time.Time
	switch state {
	case "stop":
		if value {
			until := dishrules.MoscowDay(time.Now()).AddDate(0, 0, 1)
			stoppedUntil = &until
		}
	case "archive":
		archived = &value
	default:
		return fmt.Errorf("catalog.SetDishState.validate: %w", errs.ErrInvalid)
	}
	if err := s.repo.UpdateDishAvailability(ctx, adminID, id, archived, stoppedUntil); err != nil {
		return fmt.Errorf("catalog.SetDishState.update: %w", err)
	}
	return nil
}

func (s *Service) DeleteDish(ctx context.Context, adminID, id int64) ([]string, error) {
	keys, err := s.repo.DeleteDish(ctx, adminID, id)
	if err != nil {
		return nil, fmt.Errorf("catalog.DeleteDish.delete: %w", err)
	}
	return keys, nil
}

func validateDishIngredients(ingredients *[]entity.DishIngredient) error {
	if ingredients == nil {
		return nil
	}
	seen := make(map[int64]struct{}, len(*ingredients))
	for _, ingredient := range *ingredients {
		if ingredient.ID <= 0 || ingredient.Weight <= 0 || !entity.IsValidMeasuredValue(ingredient.Weight) {
			return errs.ErrInvalid
		}
		if _, ok := seen[ingredient.ID]; ok {
			return errs.ErrInvalid
		}
		seen[ingredient.ID] = struct{}{}
	}
	return nil
}

func validateDishNutrition(n *entity.Nutrition) error {
	if n == nil {
		return nil
	}
	for _, v := range []*float64{n.Calories, n.Protein, n.Fat, n.Carbohydrates} {
		if n.IsManual {
			if v == nil || !entity.IsValidMeasuredValue(*v) {
				return errs.ErrInvalid
			}
		} else if v != nil {
			return errs.ErrInvalid
		}
	}
	return nil
}
