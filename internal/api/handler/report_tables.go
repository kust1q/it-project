package handler

import (
	"encoding/json"
	"fmt"
	"time"

	"project/internal/api/export"
)

func reportCell[T any](value *T) any {
	if value == nil {
		return nil
	}

	return *value
}

func (report dishViewsReportResponse) exportTable() (export.Table, error) {
	table := export.Table{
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
) (export.Table, error) {
	table := export.Table{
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

func (report menuCompositionReportResponse) exportTable() (export.Table, error) {
	table := export.Table{
		Headers: []string{
			"ID блюда",
			"Название блюда",
			"ID категории",
			"Название категории",
			"Вес порции, г",
			"Калорийность, ккал",
			"Белки, г",
			"Жиры, г",
			"Углеводы, г",
			"КБЖУ заданы вручную",
			"Статус блюда",
			"Аллергены (JSON)",
		},
		Rows: make([][]any, 0, len(report.Items)),
	}

	for _, item := range report.Items {
		allergens, err := json.Marshal(item.Allergens)
		if err != nil {
			return export.Table{}, fmt.Errorf(
				"menu composition allergens for dish %d: %w",
				item.DishID,
				err,
			)
		}

		table.Rows = append(table.Rows, []any{
			item.DishID,
			item.DishName,
			item.CategoryID,
			item.CategoryName,
			item.PortionWeight,
			item.Calories,
			item.Protein,
			item.Fat,
			item.Carbohydrates,
			item.IsManual,
			item.DishStatus,
			string(allergens),
		})
	}

	return table, nil
}

func (report allergenPrevalenceReportResponse) exportTable() (export.Table, error) {
	table := export.Table{
		Headers: []string{
			"ID аллергена",
			"Название аллергена",
			"Ингредиенты с аллергеном",
			"Блюда с аллергеном",
			"Всего блюд в выборке",
			"Доля блюд с аллергеном, %",
		},
		Rows: make([][]any, 0, len(report.Items)),
	}

	for _, item := range report.Items {
		table.Rows = append(table.Rows, []any{
			item.AllergenID,
			item.AllergenName,
			item.IngredientCount,
			item.DishCount,
			item.MenuDishCount,
			item.DishSharePercent,
		})
	}

	return table, nil
}

func (report ingredientUsageReportResponse) exportTable() (export.Table, error) {
	table := export.Table{
		Headers: []string{
			"ID ингредиента",
			"Название ингредиента",
			"Количество блюд",
			"Блюда (JSON)",
		},
		Rows: make([][]any, 0, len(report.Items)),
	}

	for _, item := range report.Items {
		dishes, err := json.Marshal(item.Dishes)
		if err != nil {
			return export.Table{}, fmt.Errorf(
				"ingredient usage dishes for ingredient %d: %w",
				item.IngredientID,
				err,
			)
		}

		table.Rows = append(table.Rows, []any{
			item.IngredientID,
			item.IngredientName,
			item.DishCount,
			string(dishes),
		})
	}

	return table, nil
}

func (report changeHistoryReportResponse) exportTable() (export.Table, error) {
	table, err := auditExportTable(report.Items)
	if err != nil {
		return export.Table{}, err
	}
	table.Headers = append(table.Headers, "Страница", "Размер страницы")
	for i, row := range table.Rows {
		table.Rows[i] = append(row, report.Page, report.Limit)
	}
	return table, nil
}

func auditExportTable(items []changeHistoryItemResponse) (export.Table, error) {
	table := export.Table{
		Headers: []string{
			"ID записи аудита",
			"Дата изменения (UTC)",
			"ID администратора",
			"Логин администратора",
			"Тип сущности",
			"ID сущности",
			"Операция",
			"Данные до изменения (JSON)",
			"Данные после изменения (JSON)",
		},
		Rows: make([][]any, 0, len(items)),
	}

	for _, item := range items {
		oldData, err := json.Marshal(item.OldData)
		if err != nil {
			return export.Table{}, fmt.Errorf(
				"audit old data for record %d: %w",
				item.AuditID,
				err,
			)
		}

		newData, err := json.Marshal(item.NewData)
		if err != nil {
			return export.Table{}, fmt.Errorf(
				"audit new data for record %d: %w",
				item.AuditID,
				err,
			)
		}

		table.Rows = append(table.Rows, []any{
			item.AuditID,
			item.ChangedAt.UTC().Format(time.RFC3339Nano),
			reportCell(item.AdminID),
			reportCell(item.AdminLogin),
			item.EntityType,
			item.EntityID,
			item.Operation,
			string(oldData),
			string(newData),
		})
	}

	return table, nil
}
