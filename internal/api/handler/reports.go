package handler

import (
	"strconv"

	"github.com/gin-gonic/gin"

	"project/internal/services/analytics"
)

func (h *Handler) dishViewsReport(c *gin.Context) {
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

	report, err := h.deps.Analytics.GetDishViewsReport(c.Request.Context(), input)
	if err != nil {
		h.respond(c, nil, err)
		return
	}
	h.respond(c, toDishViewsReportResponse(report), nil)
}
