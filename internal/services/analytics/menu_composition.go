package analytics

import (
	"context"
	"fmt"
	"math"

	"project/internal/domain/entity"
	"project/internal/domain/errs"
)

func (s *Service) GetMenuCompositionReport(
	ctx context.Context,
	filter entity.MenuCompositionFilter,
) ([]entity.MenuCompositionItem, error) {
	if filter.Status == "" {
		filter.Status = "all"
	}

	if err := validateMenuCompositionFilter(filter); err != nil {
		return nil, err
	}

	items, err := s.repo.GetMenuCompositionReport(ctx, filter)
	if err != nil {
		return nil, fmt.Errorf("analytics.GetMenuCompositionReport: %w", err)
	}

	return items, nil
}

func validateMenuCompositionFilter(filter entity.MenuCompositionFilter) error {
	switch filter.Status {
	case "all", "active", "stopped", "archived":
	default:
		return fmt.Errorf("analytics.menuComposition.status: %w", errs.ErrInvalid)
	}

	if filter.CategoryID != nil && *filter.CategoryID <= 0 {
		return fmt.Errorf("analytics.menuComposition.category_id: %w", errs.ErrInvalid)
	}

	if filter.AllergenID != nil && *filter.AllergenID <= 0 {
		return fmt.Errorf("analytics.menuComposition.allergen_id: %w", errs.ErrInvalid)
	}

	if !validCalorieBound(filter.MinCalories) {
		return fmt.Errorf("analytics.menuComposition.min_calories: %w", errs.ErrInvalid)
	}

	if !validCalorieBound(filter.MaxCalories) {
		return fmt.Errorf("analytics.menuComposition.max_calories: %w", errs.ErrInvalid)
	}

	if filter.MinCalories != nil && filter.MaxCalories != nil &&
		*filter.MinCalories > *filter.MaxCalories {
		return fmt.Errorf("analytics.menuComposition.calorie_range: %w", errs.ErrInvalid)
	}

	return nil
}

func validCalorieBound(value *float64) bool {
	return value == nil ||
		(*value >= 0 && !math.IsNaN(*value) && !math.IsInf(*value, 0))
}
