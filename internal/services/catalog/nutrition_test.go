package catalog

import (
	"context"
	"errors"
	"math"
	"testing"

	"project/internal/domain/entity"
	"project/internal/domain/errs"
)

func TestValidateDishNutrition(t *testing.T) {
	ptr := func(v float64) *float64 { return &v }
	manual := func() *entity.Nutrition {
		return &entity.Nutrition{IsManual: true, Calories: ptr(120.25), Protein: ptr(0), Fat: ptr(5.5), Carbohydrates: ptr(20)}
	}
	for _, tc := range []struct {
		name    string
		input   func() *entity.Nutrition
		invalid bool
	}{
		{"omitted", func() *entity.Nutrition { return nil }, false},
		{"automatic", func() *entity.Nutrition { return &entity.Nutrition{} }, false},
		{"manual", manual, false},
		{"all_zero", func() *entity.Nutrition {
			return &entity.Nutrition{IsManual: true, Calories: ptr(0), Protein: ptr(0), Fat: ptr(0), Carbohydrates: ptr(0)}
		}, false},
		{"missing_calories", func() *entity.Nutrition { n := manual(); n.Calories = nil; return n }, true},
		{"missing_protein", func() *entity.Nutrition { n := manual(); n.Protein = nil; return n }, true},
		{"missing_fat", func() *entity.Nutrition { n := manual(); n.Fat = nil; return n }, true},
		{"missing_carbs", func() *entity.Nutrition { n := manual(); n.Carbohydrates = nil; return n }, true},
		{"negative", func() *entity.Nutrition { n := manual(); n.Fat = ptr(-0.01); return n }, true},
		{"nan", func() *entity.Nutrition { n := manual(); n.Protein = ptr(math.NaN()); return n }, true},
		{"infinity", func() *entity.Nutrition { n := manual(); n.Protein = ptr(math.Inf(1)); return n }, true},
		{"precision", func() *entity.Nutrition { n := manual(); n.Calories = ptr(1.001); return n }, true},
		{"overflow", func() *entity.Nutrition { n := manual(); n.Calories = ptr(100_000_000); return n }, true},
		{"maximum", func() *entity.Nutrition { n := manual(); n.Calories = ptr(99_999_999.99); return n }, false},
		{"automatic_with_value", func() *entity.Nutrition { return &entity.Nutrition{Calories: ptr(0)} }, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := validateDishNutrition(tc.input())
			if tc.invalid && !errors.Is(err, errs.ErrInvalid) || !tc.invalid && err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}

type nutritionTestRepository struct {
	Repository
	calls int
	last  entity.Dish
}

func (r *nutritionTestRepository) UpdateDish(_ context.Context, _, id int64, d entity.Dish) (int64, error) {
	r.calls++
	r.last = d
	return id, nil
}

func TestSaveDishNutritionValidation(t *testing.T) {
	repo := &nutritionTestRepository{}
	svc := &Service{repo: repo}
	ctx := context.Background()

	invalid := entity.Dish{
		Version:   1,
		Nutrition: &entity.Nutrition{IsManual: true},
	}
	if _, err := svc.SaveDish(ctx, 1, 2, invalid); !errors.Is(err, errs.ErrInvalid) || repo.calls != 0 {
		t.Fatalf("invalid nutrition: err=%v, repository calls=%d", err, repo.calls)
	}

	n := &entity.Nutrition{IsManual: false}
	valid := entity.Dish{Version: 1, Nutrition: n}
	id, err := svc.SaveDish(ctx, 1, 2, valid)
	if err != nil || id != 2 || repo.calls != 1 || repo.last.Nutrition != n || repo.last.Version != 1 {
		t.Fatalf("valid update: id=%d, err=%v, calls=%d, dish=%+v", id, err, repo.calls, repo.last)
	}

	_, err = svc.SaveDish(ctx, 1, 2, entity.Dish{Version: 2})
	if err != nil || repo.calls != 2 || repo.last.Nutrition != nil || repo.last.Version != 2 {
		t.Fatalf("update without nutrition: err=%v, calls=%d, dish=%+v", err, repo.calls, repo.last)
	}
}

func TestSaveDishRejectsInvalidVersion(t *testing.T) {
	for _, version := range []int64{0, -1} {
		repo := &nutritionTestRepository{}
		svc := &Service{repo: repo}

		_, err := svc.SaveDish(context.Background(), 1, 2, entity.Dish{Version: version})
		if !errors.Is(err, errs.ErrInvalid) || repo.calls != 0 {
			t.Fatalf("version=%d: err=%v, repository calls=%d", version, err, repo.calls)
		}
	}
}