package handler

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"project/internal/api/export"
	"project/internal/domain/entity"
	"project/internal/services/analytics"
	"project/internal/services/dishrules"
)

func (h *Handler) exportReportsXLSX(c *gin.Context) {
	from, to := c.Query("from"), c.Query("to")
	if to == "" {
		to = dishrules.MoscowDay(time.Now()).Format(time.DateOnly)
	}

	file, err := h.reportWorkbook(c.Request.Context(), from, to)
	if errors.Is(err, export.ErrXLSXRowLimit) {
		errorResponse(c, http.StatusBadRequest, "xlsx_row_limit", "A report exceeds the XLSX sheet row limit")
		return
	}
	if err != nil {
		h.respond(c, nil, err)
		return
	}
	writeReportFile(c, "reports", file)
}

func (h *Handler) reportWorkbook(ctx context.Context, from, to string) (export.File, error) {
	views, err := h.deps.Analytics.GetDishViewsReport(ctx, analytics.DishViewsInput{From: from, To: to})
	if err != nil {
		return export.File{}, fmt.Errorf("handler.reportWorkbook.views: %w", err)
	}
	popularity, err := h.deps.Analytics.GetDishPopularityReport(ctx, analytics.DishPopularityInput{From: from, To: to})
	if err != nil {
		return export.File{}, fmt.Errorf("handler.reportWorkbook.popularity: %w", err)
	}
	menu, err := h.deps.Analytics.GetMenuCompositionReport(ctx, entity.MenuCompositionFilter{})
	if err != nil {
		return export.File{}, fmt.Errorf("handler.reportWorkbook.menu: %w", err)
	}
	allergens, err := h.deps.Analytics.GetAllergenPrevalenceReport(ctx, entity.AllergenPrevalenceFilter{})
	if err != nil {
		return export.File{}, fmt.Errorf("handler.reportWorkbook.allergens: %w", err)
	}
	ingredients, err := h.deps.Analytics.GetIngredientUsageReport(ctx, entity.IngredientUsageFilter{})
	if err != nil {
		return export.File{}, fmt.Errorf("handler.reportWorkbook.ingredients: %w", err)
	}
	audit, err := h.deps.Analytics.GetChangeHistoryReport(ctx, analytics.ChangeHistoryInput{
		From: from, To: to, Page: 1, Limit: export.XLSXMaxRows,
	})
	if err != nil {
		return export.File{}, fmt.Errorf("handler.reportWorkbook.audit: %w", err)
	}
	if len(audit) >= export.XLSXMaxRows {
		return export.File{}, export.ErrXLSXRowLimit
	}

	reports := []struct {
		name  string
		build func() (export.Table, error)
	}{
		{"Динамика просмотров", toDishViewsReportResponse(views).exportTable},
		{"Популярность блюд", func() (export.Table, error) {
			return toDishPopularityReportResponse(popularity).exportTable(false)
		}},
		{"Состав меню", toMenuCompositionReportResponse(menu).exportTable},
		{"Аллергены", toAllergenPrevalenceReportResponse(allergens).exportTable},
		{"Использование ингредиентов", toIngredientUsageReportResponse(ingredients).exportTable},
		{"История изменений", func() (export.Table, error) {
			return auditExportTable(convertSlice(audit, toChangeHistoryItemResponse))
		}},
	}
	sheets := make([]export.XLSXSheet, 0, len(reports))
	for _, report := range reports {
		table, err := report.build()
		if err != nil {
			return export.File{}, fmt.Errorf("handler.reportWorkbook.table %q: %w", report.name, err)
		}
		sheets = append(sheets, export.XLSXSheet{Name: report.name, Table: table})
	}
	return export.ExportXLSXWorkbook(sheets)
}
