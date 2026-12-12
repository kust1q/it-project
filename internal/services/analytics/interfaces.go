package analytics

import (
	"context"

	"project/internal/domain/entity"
)

type Repository interface {
	GetDishViewsReport(context.Context, entity.DishViewsFilter) (entity.DishViewsReport, error)
	GetDishPopularityReport(context.Context, entity.DishPopularityFilter) ([]entity.DishPopularityItem, error)
	GetMenuCompositionReport(context.Context, entity.MenuCompositionFilter) ([]entity.MenuCompositionItem, error)
}
