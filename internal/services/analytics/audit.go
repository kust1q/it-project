package analytics

import (
	"context"
	"fmt"
	"strings"
	"time"

	"project/internal/domain/entity"
	"project/internal/domain/errs"
)

func (s *Service) GetChangeHistoryReport(
	ctx context.Context,
	input ChangeHistoryInput,
) ([]entity.ChangeHistoryItem, error) {
	filter, err := changeHistoryFilter(input, time.Now())
	if err != nil {
		return nil, err
	}

	items, err := s.repo.GetChangeHistoryReport(ctx, filter)
	if err != nil {
		return nil, fmt.Errorf("analytics.GetChangeHistoryReport: %w", err)
	}

	return items, nil
}

func changeHistoryFilter(
	input ChangeHistoryInput,
	now time.Time,
) (entity.ChangeHistoryFilter, error) {
	if !entity.IsValidPagination(input.Page, input.Limit) {
		return entity.ChangeHistoryFilter{}, fmt.Errorf(
			"analytics.audit.pagination: %w", errs.ErrInvalid,
		)
	}

	if input.AdminID != nil && *input.AdminID <= 0 {
		return entity.ChangeHistoryFilter{}, fmt.Errorf(
			"analytics.audit.admin_id: %w", errs.ErrInvalid,
		)
	}

	if input.EntityID != nil && *input.EntityID <= 0 {
		return entity.ChangeHistoryFilter{}, fmt.Errorf(
			"analytics.audit.entity_id: %w", errs.ErrInvalid,
		)
	}

	operation := strings.ToUpper(strings.TrimSpace(input.Operation))

	switch operation {
	case "", "INSERT", "UPDATE", "DELETE":
	default:
		return entity.ChangeHistoryFilter{}, fmt.Errorf(
			"analytics.audit.operation: %w", errs.ErrInvalid,
		)
	}

	entityType := strings.TrimSpace(input.EntityType)
	if input.EntityType != "" && entityType == "" {
		return entity.ChangeHistoryFilter{}, fmt.Errorf(
			"analytics.audit.entity_type: %w", errs.ErrInvalid,
		)
	}

	from, to, err := reportPeriod(input.From, input.To, now)
	if err != nil {
		return entity.ChangeHistoryFilter{}, err
	}

	toExclusive := to.AddDate(0, 0, 1)
	if input.To == "" {
		toExclusive = now
	}

	if !from.Before(toExclusive) {
		return entity.ChangeHistoryFilter{}, fmt.Errorf(
			"analytics.audit.period: %w", errs.ErrInvalid,
		)
	}

	return entity.ChangeHistoryFilter{
		From:        from,
		ToExclusive: toExclusive,
		AdminID:     input.AdminID,
		EntityType:  entityType,
		EntityID:    input.EntityID,
		Operation:   operation,
		Page:        input.Page,
		Limit:       input.Limit,
	}, nil
}
