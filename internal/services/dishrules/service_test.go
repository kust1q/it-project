package dishrules

import (
	"slices"
	"testing"
	"time"

	"project/internal/domain/entity"
)

func pointer[T any](value T) *T { return &value }

func TestPrice(t *testing.T) {
	now := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	promotion := func(id int64, percent float64, enabled bool, from, until time.Time) entity.Promotion {
		return entity.Promotion{ID: id, DiscountPercent: percent, IsEnabled: enabled, StartsAt: from, EndsAt: until}
	}

	for _, tc := range []struct {
		name        string
		price, want float64
		promotions  []entity.Promotion
		activeIDs   []int64
	}{
		{name: "base price", price: 99.99, want: 99.99},
		{
			name: "sequential discounts with inclusive start and exclusive end", price: 100, want: 72,
			promotions: []entity.Promotion{
				promotion(1, 10, true, now, now.Add(time.Hour)),
				promotion(2, 20, true, now.Add(-time.Hour), now.Add(time.Hour)),
				promotion(3, 90, false, now.Add(-time.Hour), now.Add(time.Hour)),
				promotion(4, 90, true, now.Add(-time.Hour), now),
				promotion(5, 90, true, now.Add(time.Nanosecond), now.Add(time.Hour)),
			},
			activeIDs: []int64{1, 2},
		},
		{
			name: "round once after all discounts", price: .05, want: .04,
			promotions: []entity.Promotion{
				promotion(1, 10, true, now, now.Add(time.Hour)),
				promotion(2, 10, true, now, now.Add(time.Hour)),
			},
			activeIDs: []int64{1, 2},
		},
		{
			name: "half cent rounds up", price: .05, want: .05,
			promotions: []entity.Promotion{promotion(1, 10, true, now, now.Add(time.Hour))},
			activeIDs:  []int64{1},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := entity.Dish{Price: &tc.price, Promotions: tc.promotions}
			Price(&d, now)
			if d.FinalPrice != tc.want {
				t.Fatalf("final price = %v, want %v", d.FinalPrice, tc.want)
			}
			var ids []int64
			for _, active := range d.Promotions {
				ids = append(ids, active.ID)
			}
			if !slices.Equal(ids, tc.activeIDs) {
				t.Fatalf("active promotions = %v, want %v", ids, tc.activeIDs)
			}
		})
	}
}

func TestVisibleAtStopBoundary(t *testing.T) {
	now := time.Date(2026, 12, 6, 21, 0, 0, 0, time.UTC)
	if !Visible(entity.Dish{StoppedUntil: &now}, now) {
		t.Fatal("dish must become visible at its stop deadline")
	}
	future := now.Add(time.Nanosecond)
	if Visible(entity.Dish{StoppedUntil: &future}, now) {
		t.Fatal("dish is still stopped")
	}
	if Visible(entity.Dish{StoppedUntil: &now, IsArchived: pointer(true)}, now) {
		t.Fatal("archived dish must stay hidden even after the stop expires")
	}
}
