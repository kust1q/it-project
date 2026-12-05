package admin

import (
	"testing"

	"project/internal/domain/entity"
)

func TestValidateCategory(t *testing.T) {
	blank := "  "
	name := " Soup "
	negative := -1
	zero := 0
	for _, tc := range []struct {
		name          string
		input         entity.CategoryInput
		create, valid bool
	}{
		{"missing", entity.CategoryInput{}, true, false}, {"blank", entity.CategoryInput{Name: &blank}, true, false}, {"negative", entity.CategoryInput{Name: &name, Position: &negative}, true, false}, {"create", entity.CategoryInput{Name: &name}, true, true}, {"position only", entity.CategoryInput{Position: &zero}, false, true}, {"empty patch", entity.CategoryInput{}, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if (validateCategory(&tc.input, tc.create) == nil) != tc.valid {
				t.Fatal("unexpected validation result")
			}
		})
	}
}

func TestCategoryBoundaries(t *testing.T) {
	name := "  Category  "
	max := int(2147483647)
	in := entity.CategoryInput{Name: &name, Position: &max}
	if err := validateCategory(&in, true); err != nil || *in.Name != "Category" {
		t.Fatalf("trim/max: %+v %v", in, err)
	}
	if int64(max) < int64(^uint(0)>>1) {
		tooLarge := max + 1
		if validateCategory(&entity.CategoryInput{Position: &tooLarge}, false) == nil {
			t.Fatal("accepted out-of-range position")
		}
	}
	nul := "bad\x00name"
	if validateCategory(&entity.CategoryInput{Name: &nul}, true) == nil {
		t.Fatal("accepted NUL")
	}
}
