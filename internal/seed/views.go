package seed

import (
	"errors"
	"fmt"
	"iter"
	"math/rand/v2"
	"slices"
	"time"

	"project/internal/services/dishrules"
)

type View struct {
	DishID   int64
	ViewedAt time.Time
}

func Views(dishIDs []int64, baseDate time.Time, randomSeed int64, count int) (iter.Seq[View], error) {
	if count < 1 {
		return nil, errors.New("seed.views: count must be positive")
	}
	if baseDate.IsZero() {
		return nil, errors.New("seed.views: missing base date")
	}
	if len(dishIDs) == 0 {
		return nil, errors.New("seed.views: no eligible dishes")
	}
	ids := slices.Clone(dishIDs)
	slices.Sort(ids)
	for i, id := range ids {
		if id <= 0 || i > 0 && id == ids[i-1] {
			return nil, fmt.Errorf("seed.views: invalid or duplicate dish ID %d", id)
		}
	}
	end := dishrules.MoscowDay(baseDate)
	start := end.AddDate(0, 0, -90)
	rng := rand.New(rand.NewPCG(uint64(randomSeed), 1))
	rng.Shuffle(len(ids), func(i, j int) { ids[i], ids[j] = ids[j], ids[i] })
	popular := (len(ids) + 4) / 5
	return func(yield func(View) bool) {
		r := rand.New(rand.NewPCG(uint64(randomSeed), 2))
		for range count {
			pool := ids
			if r.IntN(2) == 0 {
				pool = ids[:popular]
			}
			id := pool[r.IntN(len(pool))]
			day := r.IntN(90)
			var second int
			switch n := r.IntN(10); {
			case n < 3:
				second = 12*3600 + r.IntN(3*3600)
			case n < 6:
				second = 18*3600 + r.IntN(4*3600)
			default:
				second = r.IntN(24 * 3600)
			}
			at := start.Add(time.Duration(day*86400+second) * time.Second)
			if !yield(View{DishID: id, ViewedAt: at}) {
				return
			}
		}
	}, nil
}
