package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"project/internal/domain/entity"
)

func (h *Handler) listMenuCategories(c *gin.Context) {
	page, limit, ok := pagination(c)
	if !ok {
		return
	}
	filter := entity.CategoryFilter{Page: page, Limit: limit, Search: c.Query("search"), Sort: c.Query("sort")}
	value, err := h.deps.Categories.Categories(c.Request.Context(), filter)
	h.respond(c, convertSlice(value.Items, toCategoryResponse), err)
}

func (h *Handler) listCategories(c *gin.Context) {
	page, limit, ok := pagination(c)
	if !ok {
		return
	}
	filter := entity.CategoryFilter{Page: page, Limit: limit, Search: c.Query("search"), Sort: c.Query("sort")}
	value, err := h.deps.Categories.Categories(c.Request.Context(), filter)
	h.respondStatus(c, http.StatusOK, toCategoryPageResponse(value), err)
}

func (h *Handler) getCategory(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	value, err := h.deps.Categories.Category(c.Request.Context(), id)
	h.respondStatus(c, http.StatusOK, toCategoryResponse(value), err)
}

func (h *Handler) createCategory(c *gin.Context) {
	var input categoryRequest
	if !bindJSON(c, &input) {
		return
	}
	value, err := h.deps.Categories.CreateCategory(c.Request.Context(), input.toEntity())
	h.respondStatus(c, http.StatusCreated, toCategoryResponse(value), err)
}

func (h *Handler) updateCategory(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	var input categoryRequest
	if !bindJSON(c, &input) {
		return
	}
	value, err := h.deps.Categories.UpdateCategory(c.Request.Context(), id, input.toEntity())
	h.respondStatus(c, http.StatusOK, toCategoryResponse(value), err)
}

func (h *Handler) deleteCategory(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	h.respondStatus(c, http.StatusNoContent, nil, h.deps.Categories.DeleteCategory(c.Request.Context(), id))
}
