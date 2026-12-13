package handler

import (
	"errors"
	"net/http"
	"strconv"

	"project/internal/domain/errs"

	"github.com/gin-gonic/gin"
)

func (h *Handler) respond(c *gin.Context, value any, err error) {
	h.respondStatus(c, http.StatusOK, value, err)
}

func (h *Handler) respondStatus(c *gin.Context, status int, value any, err error) {
	if err == nil {
		if status == http.StatusNoContent {
			c.Status(status)
		} else {
			c.JSON(status, value)
		}
		return
	}
	switch {
	case errors.Is(err, errs.ErrInvalid):
		invalid(c)
	case errors.Is(err, errs.ErrUnauthorized):
		unauthorized(c)
	case errors.Is(err, errs.ErrCategoryInUse):
		errorResponse(c, http.StatusConflict, "category_in_use", "Category is used by dishes")
	case errors.Is(err, errs.ErrAllergenInUse):
		errorResponse(c, http.StatusConflict, "allergen_in_use", "Allergen is used by ingredients")
	case errors.Is(err, errs.ErrIngredientInUse):
		errorResponse(c, http.StatusConflict, "ingredient_in_use", "Ingredient is used by dishes")
	case errors.Is(err, errs.ErrConflict):
		errorResponse(c, http.StatusConflict, "conflict", "Request conflicts with existing data")
	case errors.Is(err, errs.ErrNotFound):
		errorResponse(c, http.StatusNotFound, "not_found", "Resource not found")
	default:
		h.logger.ErrorContext(c.Request.Context(), "request failed", "error", err)
		errorResponse(c, http.StatusInternalServerError, "internal_error", "Internal server error")
	}
}

func errorResponse(c *gin.Context, status int, code, message string) {
	c.JSON(status, gin.H{"error": gin.H{"code": code, "message": message}})
}

func unauthorized(c *gin.Context) {
	errorResponse(c, http.StatusUnauthorized, "unauthorized", "Authentication required")
}

func invalid(c *gin.Context) {
	errorResponse(c, http.StatusBadRequest, "invalid_request", "Invalid request parameters")
}

func idParam(c *gin.Context) (int64, bool) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		invalid(c)
		return 0, false
	}
	return id, true
}

func bindJSON(c *gin.Context, value any) bool {
	if err := c.ShouldBindJSON(value); err != nil {
		invalid(c)
		return false
	}
	return true
}

func pagination(c *gin.Context) (page, limit int, ok bool) {
	page, pageErr := intQuery(c, "page", 1)
	limit, limitErr := intQuery(c, "limit", 20)
	if pageErr != nil || limitErr != nil {
		invalid(c)
		return 0, 0, false
	}
	return page, limit, true
}

func intQuery(c *gin.Context, name string, fallback int) (int, error) {
	if value, exists := c.GetQuery(name); exists {
		return strconv.Atoi(value)
	}
	return fallback, nil
}

func (h *Handler) health(c *gin.Context) {
	c.Status(http.StatusOK)
}

func (h *Handler) notFound(c *gin.Context) {
	errorResponse(c, http.StatusNotFound, "not_found", "Endpoint not found")
}
