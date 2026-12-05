package handler

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"project/internal/domain/entity"
	"project/internal/domain/errs"
)

const (
	defaultIngredientPage  = 1
	defaultIngredientLimit = 20
)

type IngredientAdminService interface {
	Ingredients(context.Context, entity.IngredientFilter) (entity.IngredientPage, error)
	Ingredient(context.Context, int64) (entity.Ingredient, error)
	CreateIngredient(context.Context, entity.IngredientInput) (entity.Ingredient, error)
	UpdateIngredient(context.Context, int64, entity.IngredientInput) (entity.Ingredient, error)
	DeleteIngredient(context.Context, int64) error
}

// Reject explicit null for mutable fields: omitted means unchanged, [] clears links.
type ingredientRequest entity.IngredientInput

func (r *ingredientRequest) UnmarshalJSON(data []byte) error {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return err
	}
	if fields == nil {
		return errs.ErrInvalid
	}
	for key, raw := range fields {
		switch strings.ToLower(key) {
		case "name", "calories", "protein", "fat", "carbohydrates", "allergen_ids":
			if string(raw) == "null" {
				return errs.ErrInvalid
			}
		}
	}
	type plain ingredientRequest
	return json.Unmarshal(data, (*plain)(r))
}

func (h *Handler) replyIngredient(c *gin.Context, status int, value any, err error) {
	if err == nil {
		if status == http.StatusNoContent {
			c.Status(status)
		} else {
			c.JSON(status, value)
		}
		return
	}
	var code, message string
	switch {
	case errors.Is(err, errs.ErrIngredientName):
		status, code, message = http.StatusConflict, "ingredient_name_exists", "Ingredient name already exists"
	case errors.Is(err, errs.ErrIngredientUsed):
		status, code, message = http.StatusConflict, "ingredient_in_use", "Ingredient is used by dishes"
	case errors.Is(err, errs.ErrUnknownAllergen):
		status, code, message = http.StatusBadRequest, "unknown_allergen", "Allergen does not exist"
	default:
		h.respond(c, nil, err)
		return
	}
	c.JSON(status, gin.H{"error": gin.H{"code": code, "message": message}})
}

func (h *Handler) RegisterIngredientAdmin(router *gin.Engine, s IngredientAdminService, auth gin.HandlerFunc) {
	if auth == nil {
		panic("admin session middleware required")
	}
	g := router.Group("/api/v1/admin/ingredients", auth)
	g.GET("", func(c *gin.Context) {
		f := entity.IngredientFilter{
			Page: defaultIngredientPage, Limit: defaultIngredientLimit,
			Search: c.Query("search"), Sort: c.Query("sort"),
		}
		for key, dst := range map[string]*int{"page": &f.Page, "limit": &f.Limit} {
			if raw, ok := c.GetQuery(key); ok {
				n, err := strconv.Atoi(raw)
				if err != nil {
					invalid(c)
					return
				}
				*dst = n
			}
		}
		v, err := s.Ingredients(c.Request.Context(), f)
		h.replyIngredient(c, http.StatusOK, v, err)
	})
	g.GET("/:id", func(c *gin.Context) {
		id, ok := idParam(c)
		if !ok {
			return
		}
		v, err := s.Ingredient(c.Request.Context(), id)
		h.replyIngredient(c, http.StatusOK, v, err)
	})
	g.POST("", func(c *gin.Context) {
		var in ingredientRequest
		if c.ShouldBindJSON(&in) != nil {
			invalid(c)
			return
		}
		v, err := s.CreateIngredient(c.Request.Context(), entity.IngredientInput(in))
		h.replyIngredient(c, http.StatusCreated, v, err)
	})
	g.PATCH("/:id", func(c *gin.Context) {
		id, ok := idParam(c)
		if !ok {
			return
		}
		var in ingredientRequest
		if c.ShouldBindJSON(&in) != nil {
			invalid(c)
			return
		}
		v, err := s.UpdateIngredient(c.Request.Context(), id, entity.IngredientInput(in))
		h.replyIngredient(c, http.StatusOK, v, err)
	})
	g.DELETE("/:id", func(c *gin.Context) {
		id, ok := idParam(c)
		if !ok {
			return
		}
		h.replyIngredient(c, http.StatusNoContent, nil, s.DeleteIngredient(c.Request.Context(), id))
	})
}
