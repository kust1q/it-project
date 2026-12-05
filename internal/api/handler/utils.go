package handler

import (
	"errors"
	"net/http"
	"strconv"

	"project/internal/domain/errs"

	"github.com/gin-gonic/gin"
)

func (h *Handler) respond(c *gin.Context, value any, err error) {
	if err == nil {
		c.JSON(http.StatusOK, value)
		return
	}
	if errors.Is(err, errs.ErrUnknownIngredient) {
		c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{"code": "unknown_ingredient", "message": "Ingredient does not exist"}})
		return
	}
	if errors.Is(err, errs.ErrInvalid) {
		invalid(c)
		return
	}
	if errors.Is(err, errs.ErrConflict) {
		c.JSON(http.StatusConflict, gin.H{"error": gin.H{"code": "conflict", "message": "Resource conflict"}})
		return
	}
	if errors.Is(err, errs.ErrUnauthorized) {
		unauthorized(c)
		return
	}
	if errors.Is(err, errs.ErrNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": gin.H{"code": "not_found", "message": "Resource not found"}})
		return
	}
	h.logger.ErrorContext(c.Request.Context(), "request failed", "error", err)
	c.JSON(http.StatusInternalServerError, gin.H{"error": gin.H{"code": "internal_error", "message": "Internal server error"}})
}

func unauthorized(c *gin.Context) {
	c.JSON(http.StatusUnauthorized, gin.H{"error": gin.H{"code": "unauthorized", "message": "Authentication required"}})
}

func invalid(c *gin.Context) {
	c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{"code": "invalid_request", "message": "Invalid request parameters"}})
}

func idParam(c *gin.Context) (int64, bool) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		invalid(c)
		return 0, false
	}
	return id, true
}
