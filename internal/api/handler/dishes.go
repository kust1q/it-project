package handler

import (
	"bytes"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"project/internal/domain/entity"
	"project/internal/domain/errs"
)

func (h *Handler) getVisibleDish(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	dish, err := h.deps.Menu.Dish(c.Request.Context(), id)
	h.respond(c, toDishResponse(dish), err)
}

func (h *Handler) listVisibleDishes(c *gin.Context) {
	filter, ok := dishFilter(c)
	if !ok {
		return
	}
	dishes, err := h.deps.Menu.Dishes(c.Request.Context(), filter)
	h.respond(c, toDishPageResponse(dishes), err)
}

func (h *Handler) listDishes(c *gin.Context) {
	f, ok := dishManagementFilter(c)
	if !ok {
		return
	}
	page, err := h.deps.Dishes.ListDishes(c.Request.Context(), f)
	if err != nil {
		h.respond(c, nil, err)
		return
	}
	c.JSON(http.StatusOK, toManagedDishPageResponse(page))
}

func (h *Handler) getDish(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	d, err := h.deps.Dishes.GetDish(c.Request.Context(), id)
	if err != nil {
		h.respond(c, nil, err)
		return
	}
	c.JSON(http.StatusOK, managedDish(d))
}

func (h *Handler) createDish(c *gin.Context) { h.saveDish(c, 0) }

func (h *Handler) updateDish(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	h.saveDish(c, id)
}

func (h *Handler) stopDish(c *gin.Context) { h.dishState(c, "stop") }

func (h *Handler) archiveDish(c *gin.Context) { h.dishState(c, "archive") }

func (h *Handler) deleteDish(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	keys, err := h.deps.Dishes.DeleteDish(c.Request.Context(), adminID(c), id)
	if err != nil {
		h.respond(c, nil, err)
		return
	}
	h.deps.Media.Cleanup(c.Request.Context(), keys)
	c.Status(http.StatusNoContent)
}

func (h *Handler) saveDish(c *gin.Context, id int64) {
	var request dishRequest
	if !bindJSON(c, &request) {
		return
	}
	d := request.dish()
	saved, err := h.deps.Dishes.SaveDish(c.Request.Context(), adminID(c), id, d)
	if err != nil {
		h.respond(c, nil, err)
		return
	}
	status := http.StatusOK
	if id == 0 {
		status = http.StatusCreated
	}
	c.JSON(status, gin.H{"id": saved})
}

func (h *Handler) dishState(c *gin.Context, state string) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	var body dishStateRequest
	if c.ShouldBindJSON(&body) != nil || body.Enabled == nil {
		invalid(c)
		return
	}
	if err := h.deps.Dishes.SetDishState(c.Request.Context(), adminID(c), id, state, *body.Enabled); err != nil {
		h.respond(c, nil, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func dishFilter(c *gin.Context) (entity.DishFilter, bool) {
	page, limit, ok := pagination(c)
	if !ok {
		return entity.DishFilter{}, false
	}
	filter := entity.DishFilter{Page: page, Limit: limit, Search: c.Query("search"), Sort: c.Query("sort")}
	if value, exists := c.GetQuery("category_id"); exists {
		id, err := strconv.ParseInt(value, 10, 64)
		if err != nil || id < 1 {
			invalid(c)
			return entity.DishFilter{}, false
		}
		filter.CategoryID = id
	}
	switch filter.Sort {
	case "", "name", "-name", "price", "-price", "newest":
		return filter, true
	default:
		invalid(c)
		return entity.DishFilter{}, false
	}
}

func dishManagementFilter(c *gin.Context) (entity.DishFilter, bool) {
	filter, ok := dishFilter(c)
	if !ok {
		return entity.DishFilter{}, false
	}
	filter.Status = c.Query("status")
	switch filter.Status {
	case "", "active", "stopped", "archived":
		return filter, true
	default:
		invalid(c)
		return entity.DishFilter{}, false
	}
}

func (r *dishRequest) UnmarshalJSON(data []byte) error {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return err
	}
	if fields == nil {
		return errs.ErrInvalid
	}
	for key, raw := range fields {
		if (strings.EqualFold(key, "ingredients") || strings.EqualFold(key, "nutrition")) && string(raw) == "null" {
			return errs.ErrInvalid
		}
	}
	type plain dishRequest
	return json.Unmarshal(data, (*plain)(r))
}

func (r *nutritionRequest) UnmarshalJSON(data []byte) error {
	type plain nutritionRequest
	var value plain
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&value); err != nil {
		return err
	}
	if value.IsManual == nil {
		return errs.ErrInvalid
	}
	*r = nutritionRequest(value)
	return nil
}
