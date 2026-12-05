package handler

import (
	"context"
	"errors"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"project/internal/domain/entity"
	"project/internal/domain/errs"
)

const (
	defaultAllergenPage  = 1
	defaultAllergenLimit = 20
)

type AllergenAdminService interface {
	Allergens(context.Context, entity.AllergenFilter) (entity.AllergenPage, error)
	Allergen(context.Context, int64) (entity.Allergen, error)
	CreateAllergen(context.Context, entity.AllergenInput) (entity.Allergen, error)
	UpdateAllergen(context.Context, int64, entity.AllergenInput) (entity.Allergen, error)
	DeleteAllergen(context.Context, int64) error
}

func (h *Handler) replyAllergen(c *gin.Context, status int, value any, err error) {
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
	case errors.Is(err, errs.ErrAllergenName):
		c.JSON(http.StatusConflict, gin.H{"error": gin.H{
			"code": "allergen_name_exists", "message": "Allergen name already exists",
		}})
	case errors.Is(err, errs.ErrAllergenUsed):
		c.JSON(http.StatusConflict, gin.H{"error": gin.H{
			"code": "allergen_in_use", "message": "Allergen is used by ingredients",
		}})
	default:
		h.respond(c, nil, err)
	}
}

// RegisterAllergenAdmin requires real session middleware in the running API.
func (h *Handler) RegisterAllergenAdmin(
	router *gin.Engine,
	s AllergenAdminService,
	auth gin.HandlerFunc,
) {
	if auth == nil {
		panic("admin session middleware required")
	}
	g := router.Group("/api/v1/admin/allergens", auth)

	g.GET("", func(c *gin.Context) {
		f := entity.AllergenFilter{
			Page: defaultAllergenPage, Limit: defaultAllergenLimit,
			Search: c.Query("search"), Sort: c.Query("sort"),
		}
		for key, field := range map[string]*int{"page": &f.Page, "limit": &f.Limit} {
			if raw, ok := c.GetQuery(key); ok {
				n, err := strconv.Atoi(raw)
				if err != nil {
					invalid(c)
					return
				}
				*field = n
			}
		}
		value, err := s.Allergens(c.Request.Context(), f)
		h.replyAllergen(c, http.StatusOK, value, err)
	})

	g.GET("/:id", func(c *gin.Context) {
		id, ok := idParam(c)
		if !ok {
			return
		}
		value, err := s.Allergen(c.Request.Context(), id)
		h.replyAllergen(c, http.StatusOK, value, err)
	})

	g.POST("", func(c *gin.Context) {
		var in entity.AllergenInput
		if err := c.ShouldBindJSON(&in); err != nil {
			invalid(c)
			return
		}
		value, err := s.CreateAllergen(c.Request.Context(), in)
		h.replyAllergen(c, http.StatusCreated, value, err)
	})

	g.PATCH("/:id", func(c *gin.Context) {
		id, ok := idParam(c)
		if !ok {
			return
		}
		var in entity.AllergenInput
		if err := c.ShouldBindJSON(&in); err != nil {
			invalid(c)
			return
		}
		value, err := s.UpdateAllergen(c.Request.Context(), id, in)
		h.replyAllergen(c, http.StatusOK, value, err)
	})

	g.DELETE("/:id", func(c *gin.Context) {
		id, ok := idParam(c)
		if !ok {
			return
		}
		err := s.DeleteAllergen(c.Request.Context(), id)
		h.replyAllergen(c, http.StatusNoContent, nil, err)
	})
}
