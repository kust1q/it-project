package handler

import (
	"encoding/json"
	"project/internal/domain/entity"
	"project/internal/domain/errs"
	"strings"
)

func (r *dishRequest) UnmarshalJSON(data []byte) error {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return err
	}
	if fields == nil {
		return errs.ErrInvalid
	}
	for key, raw := range fields {
		if strings.EqualFold(key, "ingredients") && string(raw) == "null" {
			return errs.ErrInvalid
		}
	}
	type plain dishRequest
	return json.Unmarshal(data, (*plain)(r))
}

func (r dishRequest) dish() entity.Dish {
	dish := entity.Dish{
		CategoryID:    r.CategoryID,
		Name:          r.Name,
		Description:   r.Description,
		PortionWeight: r.PortionWeight,
		Price:         r.Price,
		IsSignature:   r.IsSignature,
		Nutrition:     r.Nutrition,
	}
	if r.Ingredients != nil {
		ingredients := make([]entity.DishIngredient, 0, len(*r.Ingredients))
		for _, ingredient := range *r.Ingredients {
			ingredients = append(ingredients, entity.DishIngredient{ID: ingredient.IngredientID, Weight: ingredient.Weight})
		}
		dish.Ingredients = &ingredients
	}
	return dish
}
