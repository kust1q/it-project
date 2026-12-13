package handler

import (
	"strconv"

	"github.com/gin-gonic/gin"

	"project/internal/api/reportexport"
	"project/internal/domain/entity"
	"project/internal/services/analytics"
)

func (h *Handler) dishViewsReport(c *gin.Context) {
	format, ok := reportFormat(c)
	if !ok {
		return
	}

	query := c.Request.URL.Query()

	input := analytics.DishViewsInput{
		From:  query.Get("from"),
		To:    query.Get("to"),
		Grain: query.Get("grain"),
	}

	if query.Has("dish_id") {
		id, err := strconv.ParseInt(query.Get("dish_id"), 10, 64)
		if err != nil {
			invalid(c)
			return
		}

		input.DishID = &id
	}

	report, err := h.deps.Analytics.GetDishViewsReport(
		c.Request.Context(),
		input,
	)
	if err != nil {
		h.respond(c, nil, err)
		return
	}

	response := toDishViewsReportResponse(report)

	h.respondReport(
		c,
		format,
		"views",
		response,
		response.exportTable,
	)
}

func optionalReportInt64(c *gin.Context, name string) (*int64, bool) {
	raw, exists := c.GetQuery(name)
	if !exists {
		return nil, true
	}

	value, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		invalid(c)
		return nil, false
	}

	return &value, true
}

func (h *Handler) dishPopularityReport(c *gin.Context) {
	format, ok := reportFormat(c)
	if !ok {
		return
	}

	categoryID, ok := optionalReportInt64(c, "category_id")
	if !ok {
		return
	}

	minCategoryViews, ok := optionalReportInt64(c, "min_category_views")
	if !ok {
		return
	}

	input := analytics.DishPopularityInput{
		From:             c.Query("from"),
		To:               c.Query("to"),
		CategoryID:       categoryID,
		Status:           c.Query("status"),
		MinCategoryViews: minCategoryViews,
	}

	items, err := h.deps.Analytics.GetDishPopularityReport(
		c.Request.Context(),
		input,
	)
	if err != nil {
		h.respond(c, nil, err)
		return
	}

	response := toDishPopularityReportResponse(items)

	h.respondReport(
		c,
		format,
		"popularity",
		response,
		func() (reportexport.Table, error) {
			return response.exportTable(minCategoryViews != nil)
		},
	)
}

func optionalReportFloat64(c *gin.Context, name string) (*float64, bool) {
	raw, exists := c.GetQuery(name)
	if !exists {
		return nil, true
	}

	value, err := strconv.ParseFloat(raw, 64)
	if err != nil {
		invalid(c)
		return nil, false
	}

	return &value, true
}

func (h *Handler) menuCompositionReport(c *gin.Context) {
	format, ok := reportFormat(c)
	if !ok {
		return
	}

	categoryID, ok := optionalReportInt64(c, "category_id")
	if !ok {
		return
	}

	allergenID, ok := optionalReportInt64(c, "allergen_id")
	if !ok {
		return
	}

	minCalories, ok := optionalReportFloat64(c, "min_calories")
	if !ok {
		return
	}

	maxCalories, ok := optionalReportFloat64(c, "max_calories")
	if !ok {
		return
	}

	filter := entity.MenuCompositionFilter{
		CategoryID:  categoryID,
		AllergenID:  allergenID,
		MinCalories: minCalories,
		MaxCalories: maxCalories,
		Status:      c.Query("status"),
	}

	items, err := h.deps.Analytics.GetMenuCompositionReport(
		c.Request.Context(),
		filter,
	)
	if err != nil {
		h.respond(c, nil, err)
		return
	}

	response := toMenuCompositionReportResponse(items)

	h.respondReport(
		c,
		format,
		"menu-composition",
		response,
		response.exportTable,
	)
}

func (h *Handler) allergenPrevalenceReport(c *gin.Context) {
	format, ok := reportFormat(c)
	if !ok {
		return
	}

	categoryID, ok := optionalReportInt64(c, "category_id")
	if !ok {
		return
	}

	allergenID, ok := optionalReportInt64(c, "allergen_id")
	if !ok {
		return
	}

	filter := entity.AllergenPrevalenceFilter{
		CategoryID: categoryID,
		AllergenID: allergenID,
		Status:     c.Query("status"),
	}

	items, err := h.deps.Analytics.GetAllergenPrevalenceReport(
		c.Request.Context(),
		filter,
	)
	if err != nil {
		h.respond(c, nil, err)
		return
	}

	response := toAllergenPrevalenceReportResponse(items)

	h.respondReport(
		c,
		format,
		"allergens",
		response,
		response.exportTable,
	)
}

func (h *Handler) ingredientUsageReport(c *gin.Context) {
	format, ok := reportFormat(c)
	if !ok {
		return
	}

	categoryID, ok := optionalReportInt64(c, "category_id")
	if !ok {
		return
	}

	ingredientID, ok := optionalReportInt64(c, "ingredient_id")
	if !ok {
		return
	}

	var onlyUnused bool
	if raw, exists := c.GetQuery("only_unused"); exists {
		switch raw {
		case "true":
			onlyUnused = true
		case "false":
			onlyUnused = false
		default:
			invalid(c)
			return
		}
	}

	filter := entity.IngredientUsageFilter{
		CategoryID:   categoryID,
		IngredientID: ingredientID,
		OnlyUnused:   onlyUnused,
	}

	items, err := h.deps.Analytics.GetIngredientUsageReport(
		c.Request.Context(),
		filter,
	)
	if err != nil {
		h.respond(c, nil, err)
		return
	}

	response := toIngredientUsageReportResponse(items)

	h.respondReport(
		c,
		format,
		"ingredients",
		response,
		response.exportTable,
	)
}

func (h *Handler) changeHistoryReport(c *gin.Context) {
	format, ok := reportFormat(c)
	if !ok {
		return
	}

	adminID, ok := optionalReportInt64(c, "admin_id")
	if !ok {
		return
	}

	entityID, ok := optionalReportInt64(c, "entity_id")
	if !ok {
		return
	}

	page, limit, ok := pagination(c)
	if !ok {
		return
	}

	input := analytics.ChangeHistoryInput{
		From:       c.Query("from"),
		To:         c.Query("to"),
		AdminID:    adminID,
		EntityType: c.Query("entity_type"),
		EntityID:   entityID,
		Operation:  c.Query("operation"),
		Page:       page,
		Limit:      limit,
	}

	items, err := h.deps.Analytics.GetChangeHistoryReport(
		c.Request.Context(),
		input,
	)
	if err != nil {
		h.respond(c, nil, err)
		return
	}

	response := toChangeHistoryReportResponse(items, page, limit)

	h.respondReport(
		c,
		format,
		"audit",
		response,
		response.exportTable,
	)
}
