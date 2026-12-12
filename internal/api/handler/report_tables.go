package handler

import (
	"time"

	"project/internal/api/reportexport"
)

func reportCell[T any](value *T) any {
	if value == nil {
		return nil
	}

	return *value
}

func (report dishViewsReportResponse) exportTable() (reportexport.Table, error) {
	table := reportexport.Table{
		Headers: []string{
			"Начало периода",
			"Конец периода",
			"Просмотры",
			"Уникальные блюда",
			"Изменение просмотров",
			"Изменение просмотров, %",
			"Время обновления статистики (UTC)",
		},
		Rows: make([][]any, 0, len(report.Periods)),
	}

	refreshedAt := report.Meta.RefreshedAt.UTC().Format(time.RFC3339Nano)

	for _, period := range report.Periods {
		table.Rows = append(table.Rows, []any{
			period.PeriodStart,
			period.PeriodEnd,
			period.Views,
			period.UniqueDishes,
			reportCell(period.ViewsChange),
			reportCell(period.ViewsChangePercent),
			refreshedAt,
		})
	}

	return table, nil
}

func (report dishPopularityReportResponse) exportTable(
	includeCategoryViews bool,
) (reportexport.Table, error) {
	table := reportexport.Table{
		Headers: []string{
			"ID блюда",
			"Название блюда",
			"ID категории",
			"Название категории",
			"Статус блюда",
			"Просмотры",
			"Доля просмотров, %",
			"Место в рейтинге",
		},
		Rows: make([][]any, 0, len(report.Items)),
	}

	if includeCategoryViews {
		table.Headers = append(
			table.Headers,
			"Просмотры категории",
		)
	}

	for _, item := range report.Items {
		row := []any{
			item.DishID,
			item.DishName,
			reportCell(item.CategoryID),
			reportCell(item.CategoryName),
			item.DishStatus,
			item.Views,
			item.ViewSharePercent,
			item.RankPosition,
		}

		if includeCategoryViews {
			row = append(row, reportCell(item.CategoryViews))
		}

		table.Rows = append(table.Rows, row)
	}

	return table, nil
}
