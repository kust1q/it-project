package admin

import (
	"errors"
	"math"
	"testing"

	"project/internal/domain/entity"
	"project/internal/domain/errs"
)

func ingredientPtr[T any](v T) *T { return &v }

func TestValidateIngredient(t *testing.T) {
	valid := func() entity.IngredientInput {
		return entity.IngredientInput{
			Name: ingredientPtr(" Flour "), Calories: ingredientPtr(100.0), Protein: ingredientPtr(0.0), Fat: ingredientPtr(1.25), Carbohydrates: ingredientPtr(20.0),
		}
	}
	cases := []struct {
		name   string
		create bool
		change func(*entity.IngredientInput)
		bad    bool
	}{
		{"valid", true, func(*entity.IngredientInput) {}, false},
		{"missing_name", true, func(i *entity.IngredientInput) { i.Name = nil }, true},
		{"blank", true, func(i *entity.IngredientInput) { i.Name = ingredientPtr("  ") }, true},
		{"nul", true, func(i *entity.IngredientInput) { i.Name = ingredientPtr("a\x00b") }, true},
		{"missing_calories", true, func(i *entity.IngredientInput) { i.Calories = nil }, true},
		{"missing_protein", true, func(i *entity.IngredientInput) { i.Protein = nil }, true},
		{"missing_fat", true, func(i *entity.IngredientInput) { i.Fat = nil }, true},
		{"missing_carbs", true, func(i *entity.IngredientInput) { i.Carbohydrates = nil }, true},
		{"negative", true, func(i *entity.IngredientInput) { i.Calories = ingredientPtr(-1.0) }, true},
		{"overflow", true, func(i *entity.IngredientInput) { i.Fat = ingredientPtr(100_000_000.0) }, true},
		{"max", true, func(i *entity.IngredientInput) { i.Fat = ingredientPtr(maxNumeric10_2) }, false},
		{"precision", true, func(i *entity.IngredientInput) { i.Fat = ingredientPtr(0.001) }, true},
		{"nan", true, func(i *entity.IngredientInput) { i.Fat = ingredientPtr(math.NaN()) }, true},
		{"inf", true, func(i *entity.IngredientInput) { i.Fat = ingredientPtr(math.Inf(1)) }, true},
		{"duplicate_link", true, func(i *entity.IngredientInput) { i.AllergenIDs = ingredientPtr([]int64{1, 1}) }, true},
		{"bad_link", true, func(i *entity.IngredientInput) { i.AllergenIDs = ingredientPtr([]int64{0}) }, true},
		{"multiple_links", true, func(i *entity.IngredientInput) { i.AllergenIDs = ingredientPtr([]int64{1, 2}) }, false},
		{"empty_patch", false, func(i *entity.IngredientInput) { *i = entity.IngredientInput{} }, true},
		{"clear_links", false, func(i *entity.IngredientInput) { *i = entity.IngredientInput{AllergenIDs: ingredientPtr([]int64{})} }, false},
		{"partial", false, func(i *entity.IngredientInput) { *i = entity.IngredientInput{Protein: ingredientPtr(0.0)} }, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			in := valid()
			tc.change(&in)
			err := validateIngredient(&in, tc.create)
			if tc.bad && !errors.Is(err, errs.ErrInvalid) || !tc.bad && err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if err == nil && in.Name != nil && *in.Name != "Flour" {
				t.Fatalf("name was not trimmed: %q", *in.Name)
			}
		})
	}
}

func TestValidateIngredientFilter(t *testing.T) {
	for _, f := range []entity.IngredientFilter{{Page: 1, Limit: 20}, {Page: 1, Limit: 100, Sort: "-calories"}, {Page: 1, Limit: 1, Sort: "name"}} {
		if err := validateIngredientFilter(f); err != nil {
			t.Fatal(err)
		}
	}
	for _, f := range []entity.IngredientFilter{{Page: 0, Limit: 20}, {Page: 1_000_001, Limit: 20}, {Page: 1, Limit: 0}, {Page: 1, Limit: 101}, {Page: 1, Limit: 20, Sort: "bad"}, {Page: 1, Limit: 20, Search: "\x00"}} {
		if !errors.Is(validateIngredientFilter(f), errs.ErrInvalid) {
			t.Fatalf("accepted %+v", f)
		}
	}
}
