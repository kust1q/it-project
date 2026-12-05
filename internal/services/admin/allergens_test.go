package admin

import (
	"errors"
	"testing"

	"project/internal/domain/entity"
	"project/internal/domain/errs"
)

func TestValidateAllergen(t *testing.T) {
	for _, tc := range []struct {
		name  string
		input string
		want  string
		valid bool
	}{
		{"missing", "", "", false},
		{"blank", " \t\n", "", false},
		{"nul", "Milk\x00", "", false},
		{"valid", "Milk", "Milk", true},
		{"trim", "  Молоко  ", "Молоко", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := entity.AllergenInput{Name: tc.input}
			err := validateAllergen(&in)
			if tc.valid {
				if err != nil || in.Name != tc.want {
					t.Fatalf("name=%q, err=%v", in.Name, err)
				}
			} else if !errors.Is(err, errs.ErrInvalid) {
				t.Fatalf("expected invalid request, got %v", err)
			}
		})
	}
}

func TestValidateAllergenFilter(t *testing.T) {
	for _, tc := range []struct {
		name  string
		f     entity.AllergenFilter
		valid bool
	}{
		{"default", entity.AllergenFilter{Page: 1, Limit: 20}, true},
		{"name", entity.AllergenFilter{Page: 1, Limit: 1, Sort: "name"}, true},
		{"descending", entity.AllergenFilter{Page: 2, Limit: 100, Sort: "-name"}, true},
		{"invalid_sort", entity.AllergenFilter{Page: 1, Limit: 20, Sort: "id"}, false},
		{"invalid_page", entity.AllergenFilter{Page: 0, Limit: 20}, false},
		{"excessive_page", entity.AllergenFilter{Page: maxAllergenPage + 1, Limit: 20}, false},
		{"invalid_limit", entity.AllergenFilter{Page: 1, Limit: 0}, false},
		{"excessive_limit", entity.AllergenFilter{Page: 1, Limit: 101}, false},
		{"invalid_search", entity.AllergenFilter{Page: 1, Limit: 20, Search: "\x00"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := validateAllergenFilter(tc.f)
			if tc.valid && err != nil || !tc.valid && !errors.Is(err, errs.ErrInvalid) {
				t.Fatalf("unexpected result: %v", err)
			}
		})
	}
}
