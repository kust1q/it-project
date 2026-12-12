package analytics

import (
	"context"
	"fmt"

	"project/internal/domain/entity"
	"project/internal/domain/errs"
)

func (s *Service) GetAllergenPrevalenceReport(
	ctx context.Context,
	filter entity.AllergenPrevalenceFilter,
) ([]entity.AllergenPrevalenceItem, error) {
	if filter.Status == "" {
		filter.Status = "all"
	}

	switch filter.Status {
	case "all", "active", "stopped", "archived":
	default:
		return nil, fmt.Errorf("analytics.allergens.status: %w", errs.ErrInvalid)
	}

	if filter.CategoryID != nil && *filter.CategoryID <= 0 {
		return nil, fmt.Errorf("analytics.allergens.category_id: %w", errs.ErrInvalid)
	}

	if filter.AllergenID != nil && *filter.AllergenID <= 0 {
		return nil, fmt.Errorf("analytics.allergens.allergen_id: %w", errs.ErrInvalid)
	}

	items, err := s.repo.GetAllergenPrevalenceReport(ctx, filter)
	if err != nil {
		return nil, fmt.Errorf("analytics.GetAllergenPrevalenceReport: %w", err)
	}

	return items, nil
}
