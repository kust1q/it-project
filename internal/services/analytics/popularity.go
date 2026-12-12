package analytics

import (
	"context"
	"fmt"
	"time"

	"project/internal/domain/entity"
	"project/internal/domain/errs"
)

func (s *Service) GetDishPopularityReport(
	ctx context.Context,
	input DishPopularityInput,
) ([]entity.DishPopularityItem, error) {
	filter, err := dishPopularityFilter(input, time.Now())
	if err != nil {
		return nil, err
	}

	items, err := s.repo.GetDishPopularityReport(ctx, filter)
	if err != nil {
		return nil, fmt.Errorf("analytics.GetDishPopularityReport: %w", err)
	}

	return items, nil
}

func dishPopularityFilter(
	input DishPopularityInput,
	now time.Time,
) (entity.DishPopularityFilter, error) {
	status := input.Status
	if status == "" {
		status = "all"
	}

	switch status {
	case "all", "active", "stopped", "archived", "deleted":
	default:
		return entity.DishPopularityFilter{}, fmt.Errorf(
			"analytics.popularity.status: %w", errs.ErrInvalid,
		)
	}

	if input.CategoryID != nil && *input.CategoryID <= 0 {
		return entity.DishPopularityFilter{}, fmt.Errorf(
			"analytics.popularity.category_id: %w", errs.ErrInvalid,
		)
	}

	if input.MinCategoryViews != nil && *input.MinCategoryViews < 0 {
		return entity.DishPopularityFilter{}, fmt.Errorf(
			"analytics.popularity.min_category_views: %w", errs.ErrInvalid,
		)
	}

	from, to, err := reportPeriod(input.From, input.To, now)
	if err != nil {
		return entity.DishPopularityFilter{}, err
	}

	toExclusive := to.AddDate(0, 0, 1)
	if input.To == "" {
		toExclusive = now
	}

	if !from.Before(toExclusive) {
		return entity.DishPopularityFilter{}, fmt.Errorf(
			"analytics.popularity.period: %w", errs.ErrInvalid,
		)
	}

	return entity.DishPopularityFilter{
		From:             from,
		ToExclusive:      toExclusive,
		CategoryID:       input.CategoryID,
		Status:           status,
		MinCategoryViews: input.MinCategoryViews,
	}, nil
}
