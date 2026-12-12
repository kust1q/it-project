package analytics

import (
	"context"
	"fmt"
	"time"

	"project/internal/domain/entity"
	"project/internal/domain/errs"
	"project/internal/services/dishrules"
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

	today := dishrules.MoscowDay(now)
	to := today
	if input.To != "" {
		parsed, err := time.ParseInLocation(time.DateOnly, input.To, today.Location())
		if err != nil {
			return entity.DishViewsFilter{}, fmt.Errorf("analytics.views.to: %w", errs.ErrInvalid)
		}
		to = parsed
	}

	from := to.AddDate(0, 0, -29)
	if input.From != "" {
		parsed, err := time.ParseInLocation(time.DateOnly, input.From, today.Location())
		if err != nil {
			return entity.DishViewsFilter{}, fmt.Errorf("analytics.views.from: %w", errs.ErrInvalid)
		}
		from = parsed
	}
	if from.After(to) {
		return entity.DishViewsFilter{}, fmt.Errorf("analytics.views.period: %w", errs.ErrInvalid)
	}

	return entity.DishViewsFilter{
		From:   from,
		To:     to,
		Grain:  grain,
		DishID: input.DishID,
	}, nil
}
