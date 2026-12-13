package menu

import (
	"context"
	"fmt"
	"project/internal/domain/errs"
	"project/internal/services/dishrules"
	"slices"
	"strings"
	"time"

	"project/internal/domain/entity"
)

func (s *Service) Categories(ctx context.Context) ([]entity.Category, error) {
	categories, err := s.repo.ListMenuCategories(ctx)
	if err != nil {
		return nil, fmt.Errorf("menu.Categories.get: %w", err)
	}
	return categories, nil
}

func (s *Service) Category(ctx context.Context, id int64) (entity.Category, error) {
	category, err := s.repo.GetCategory(ctx, id)
	if err != nil {
		return category, fmt.Errorf("menu.Category.get: %w", err)
	}
	return category, nil
}

func (s *Service) Dishes(ctx context.Context, filter entity.DishFilter) (entity.Page, error) {
	if !entity.IsValidPagination(filter.Page, filter.Limit) {
		return entity.Page{}, fmt.Errorf("menu.Dishes.pagination: %w", errs.ErrInvalid)
	}
	now := time.Now()
	dishes, err := s.repo.ListDishes(ctx, filter.CategoryID, strings.TrimSpace(filter.Search))
	if err != nil {
		return entity.Page{}, fmt.Errorf("menu.Dishes.list: %w", err)
	}
	dishes = slices.DeleteFunc(dishes, func(d entity.Dish) bool { return !dishrules.Visible(d, now) })
	byPrice := filter.Sort == "price" || filter.Sort == "-price"
	if !byPrice {
		dishes = dishrules.Page(dishes, filter, false)
	}
	if err := s.repo.LoadDishPromotions(ctx, dishes); err != nil {
		return entity.Page{}, fmt.Errorf("menu.Dishes.promotions: %w", err)
	}
	for i := range dishes {
		dishrules.Price(&dishes[i], now)
	}
	if byPrice {
		dishes = dishrules.Page(dishes, filter, true)
	}
	if err := s.repo.LoadDishRelations(ctx, dishes, false); err != nil {
		return entity.Page{}, fmt.Errorf("menu.Dishes.photos: %w", err)
	}
	for i := range dishes {
		dishrules.Public(&dishes[i])
	}
	return entity.Page{Items: dishes, Page: filter.Page, Limit: filter.Limit}, nil
}

func (s *Service) Dish(ctx context.Context, id int64) (entity.Dish, error) {
	dish, err := s.repo.GetDish(ctx, id)
	if err != nil {
		return entity.Dish{}, fmt.Errorf("menu.Dish.get: %w", err)
	}
	now := time.Now()
	if !dishrules.Visible(dish, now) {
		return entity.Dish{}, fmt.Errorf("menu.Dish.visibility: %w", errs.ErrNotFound)
	}
	dishes := []entity.Dish{dish}
	if err := s.repo.LoadDishPromotions(ctx, dishes); err != nil {
		return entity.Dish{}, fmt.Errorf("menu.Dish.promotions: %w", err)
	}
	if err := s.repo.LoadDishRelations(ctx, dishes, true); err != nil {
		return entity.Dish{}, fmt.Errorf("menu.Dish.details: %w", err)
	}
	dish = dishes[0]
	dishrules.Price(&dish, now)
	dishrules.Public(&dish)
	if err := s.repo.CreateDishView(ctx, id); err != nil {
		s.logger.ErrorContext(ctx, "failed to record dish view", "dish_id", id, "error", err)
	}
	return dish, nil
}
