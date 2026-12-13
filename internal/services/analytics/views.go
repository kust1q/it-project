package analytics

import (
	"context"
	"fmt"
	"time"

	"project/internal/domain/entity"
	"project/internal/domain/errs"
)

func (s *Service) GetDishViewsReport(
	ctx context.Context,
	input DishViewsInput,
) (entity.DishViewsReport, error) {
	filter, err := dishViewsFilter(input, time.Now())
	if err != nil {
		return entity.DishViewsReport{}, err
	}

	report, err := s.repo.GetDishViewsReport(ctx, filter)
	if err != nil {
		return entity.DishViewsReport{}, fmt.Errorf("analytics.GetDishViewsReport: %w", err)
	}
	return report, nil
}

func dishViewsFilter(input DishViewsInput, now time.Time) (entity.DishViewsFilter, error) {
	grain := input.Grain
	if grain == "" {
		grain = "day"
	}
	if grain != "day" && grain != "week" {
		return entity.DishViewsFilter{}, fmt.Errorf("analytics.views.grain: %w", errs.ErrInvalid)
	}
	if input.DishID != nil && *input.DishID <= 0 {
		return entity.DishViewsFilter{}, fmt.Errorf("analytics.views.dish_id: %w", errs.ErrInvalid)
	}

	from, to, err := reportPeriod(input.From, input.To, now)
	if err != nil {
		return entity.DishViewsFilter{}, err
	}

	return entity.DishViewsFilter{
		From:   from,
		To:     to,
		Grain:  grain,
		DishID: input.DishID,
	}, nil
}
