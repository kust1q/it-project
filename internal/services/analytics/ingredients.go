package analytics

import (
	"context"
	"fmt"

	"project/internal/domain/entity"
	"project/internal/domain/errs"
)

func (s *Service) GetIngredientUsageReport(
	ctx context.Context,
	filter entity.IngredientUsageFilter,
) ([]entity.IngredientUsageItem, error) {
	if filter.CategoryID != nil && *filter.CategoryID <= 0 {
		return nil, fmt.Errorf("analytics.ingredients.category_id: %w", errs.ErrInvalid)
	}

	if filter.IngredientID != nil && *filter.IngredientID <= 0 {
		return nil, fmt.Errorf("analytics.ingredients.ingredient_id: %w", errs.ErrInvalid)
	}

	items, err := s.repo.GetIngredientUsageReport(ctx, filter)
	if err != nil {
		return nil, fmt.Errorf("analytics.GetIngredientUsageReport: %w", err)
	}

	return items, nil
}
