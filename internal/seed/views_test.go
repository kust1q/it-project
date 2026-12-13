package seed

import (
	"slices"
	"testing"
	"time"
)

func TestViews(t *testing.T) {
	base := time.Date(2026, 12, 1, 0, 0, 0, 0, time.FixedZone("MSK", 3*3600))
	ids := make([]int64, 108)
	for i := range ids {
		ids[i] = int64(i + 1)
	}
	seq, err := Views(ids, base, 42, 5000)
	if err != nil {
		t.Fatal(err)
	}
	first := slices.Collect(seq)
	if len(first) != 5000 {
		t.Fatalf("got %d views", len(first))
	}
	slices.Reverse(ids)
	again, err := Views(ids, base, 42, 5000)
	if err != nil {
		t.Fatal(err)
	}
	sameView := func(a, b View) bool { return a.DishID == b.DishID && a.ViewedAt.Equal(b.ViewedAt) }
	if !slices.EqualFunc(first, slices.Collect(seq), sameView) || !slices.EqualFunc(first, slices.Collect(again), sameView) {
		t.Fatal("stream changed on replay or input reorder")
	}
	other, err := Views(ids, base, 43, 5000)
	if err != nil {
		t.Fatal(err)
	}
	if slices.EqualFunc(first, slices.Collect(other), sameView) {
		t.Fatal("seed ignored")
	}
	start := base.AddDate(0, 0, -90)
	days := map[string]bool{}
	counts := make([]int, len(ids))
	peak := 0
	for _, v := range first {
		if v.DishID < 1 || v.DishID > int64(len(ids)) || v.ViewedAt.Before(start) || !v.ViewedAt.Before(base) {
			t.Fatalf("invalid view %+v", v)
		}
		counts[v.DishID-1]++
		days[v.ViewedAt.Format(time.DateOnly)] = true
		h := v.ViewedAt.Hour()
		if h >= 12 && h < 15 || h >= 18 && h < 22 {
			peak++
		}
	}
	slices.Sort(counts)
	top := 0
	for _, n := range counts[len(counts)-22:] {
		top += n
	}
	t.Logf("views=%d days=%d peak=%d top22=%d", len(first), len(days), peak, top)
	if len(days) != 90 || peak < 3000 || top < 2500 {
		t.Fatal("unexpected distribution")
	}
	large, err := Views(ids, base, 42, 100000)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for v := range large {
		if n < len(first) && !sameView(first[n], v) {
			t.Fatalf("different prefix at %d", n)
		}
		n++
	}
	if n != 100000 {
		t.Fatalf("got %d benchmark views", n)
	}
}

func TestViewsValidation(t *testing.T) {
	base := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	for _, bad := range [][]int64{nil, {0}, {-1}, {2, 1, 2}} {
		if _, err := Views(bad, base, 42, 1); err == nil {
			t.Fatalf("accepted %v", bad)
		}
	}
	if _, err := Views([]int64{1}, base, 42, 0); err == nil {
		t.Fatal("accepted zero count")
	}
	if _, err := Views([]int64{1}, time.Time{}, 42, 1); err == nil {
		t.Fatal("accepted zero date")
	}
	ids := []int64{17}
	seq, err := Views(ids, base, -1, 100000)
	if err != nil {
		t.Fatal(err)
	}
	ids[0] = 99
	for v := range seq {
		if v.DishID != 17 {
			t.Fatal("input slice was not copied")
		}
		break
	}
}
