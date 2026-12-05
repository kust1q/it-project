package admin

import (
	"errors"
	"math"
	"testing"

	"project/internal/domain/entity"
	"project/internal/domain/errs"
)

func TestValidateDishIngredients(t *testing.T) {
	for _, tc := range []struct {
		name    string
		items   *[]entity.DishIngredient
		invalid bool
	}{
		{"omitted", nil, false},
		{"empty", ingredientPtr([]entity.DishIngredient{}), false},
		{"valid", ingredientPtr([]entity.DishIngredient{{ID: 1, Weight: 12.25}, {ID: 2, Weight: 0.01}}), false},
		{"zero_id", ingredientPtr([]entity.DishIngredient{{ID: 0, Weight: 1}}), true},
		{"zero_weight", ingredientPtr([]entity.DishIngredient{{ID: 1, Weight: 0}}), true},
		{"negative_weight", ingredientPtr([]entity.DishIngredient{{ID: 1, Weight: -1}}), true},
		{"overflow", ingredientPtr([]entity.DishIngredient{{ID: 1, Weight: 100_000_000}}), true},
		{"precision", ingredientPtr([]entity.DishIngredient{{ID: 1, Weight: 0.001}}), true},
		{"nan", ingredientPtr([]entity.DishIngredient{{ID: 1, Weight: math.NaN()}}), true},
		{"duplicate", ingredientPtr([]entity.DishIngredient{{ID: 1, Weight: 1}, {ID: 1, Weight: 2}}), true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := validateDishIngredients(tc.items)
			if tc.invalid && !errors.Is(err, errs.ErrInvalid) || !tc.invalid && err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}
