package showcase

import (
	"context"
	"slices"
	"testing"
	"time"

	"project/internal/domain/entity"
)

type testRepository struct {
	Repository
	dishes      []entity.Dish
	current     *entity.DishDaySelection
	stats       []entity.DishViewStats
	saved       *entity.DishDaySelection
	cleared     bool
	lockBusy    bool
	from, until time.Time
}

func (r *testRepository) GetRestaurant(context.Context) (entity.Restaurant, error) {
	return entity.Restaurant{ID: 1}, nil
}

func (r *testRepository) ListDishes(context.Context, int64, string) ([]entity.Dish, error) {
	return slices.Clone(r.dishes), nil
}

func (r *testRepository) LoadDishPromotions(context.Context, []entity.Dish) error { return nil }

func (r *testRepository) LoadDishRelations(context.Context, []entity.Dish, bool) error { return nil }

func (r *testRepository) TryDishDayLock(ctx context.Context, action func(context.Context) error) (bool, error) {
	if r.lockBusy {
		return false, nil
	}
	return true, action(ctx)
}

func (r *testRepository) GetDishDay(context.Context) (*entity.DishDaySelection, error) {
	return r.current, nil
}

func (r *testRepository) ListDishViewStats(_ context.Context, from, until time.Time) ([]entity.DishViewStats, error) {
	r.from, r.until = from, until
	return r.stats, nil
}

func (r *testRepository) UpsertDishDay(_ context.Context, selection entity.DishDaySelection) (bool, error) {
	r.saved = &selection
	return true, nil
}

func (r *testRepository) DeleteDishDay(context.Context) error {
	r.cleared = true
	return nil
}

func TestSelectDishDay(t *testing.T) {
	now := time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)
	start := time.Date(2026, 12, 5, 21, 0, 0, 0, time.UTC)
	views := func(dishID, count, lastID int64, first, last time.Duration) entity.DishViewStats {
		return entity.DishViewStats{DishID: dishID, Count: count, LastID: lastID, FirstView: now.Add(first), LastView: now.Add(last)}
	}
	previous := func(dishID int64, selectedAt time.Time) *entity.DishDaySelection {
		return &entity.DishDaySelection{DishID: dishID, SelectedAt: selectedAt}
	}
	first := views(1, 4, 9, -2*time.Hour, -15*time.Minute)
	leader := views(2, 5, 10, -2*time.Hour, -10*time.Minute)
	stopped := views(3, 20, 11, -2*time.Hour, -5*time.Minute)
	visible := []entity.Dish{{ID: 1}, {ID: 2}}

	for _, tc := range []struct {
		name                string
		current             *entity.DishDaySelection
		stats               []entity.DishViewStats
		want                int64
		save, clear         bool
		skipStats, lockBusy bool
	}{
		{name: "no views"},
		{name: "only hidden views", stats: []entity.DishViewStats{stopped}},
		{name: "clear hidden current without another candidate", current: previous(3, now.Add(-time.Minute)), stats: []entity.DishViewStats{stopped}, clear: true},
		{name: "no selection while another request selects", stats: []entity.DishViewStats{first, leader}, lockBusy: true},
		{name: "wait an hour before first selection", stats: []entity.DishViewStats{views(1, 1, 1, -time.Hour+time.Second, -time.Hour+time.Second)}},
		{name: "select at exact hour", stats: []entity.DishViewStats{views(1, 1, 1, -time.Hour, -time.Hour)}, want: 1, save: true},
		{name: "exclude stopped leader", stats: []entity.DishViewStats{first, leader, stopped}, want: 2, save: true},
		{name: "keep selected dish for an hour", current: previous(1, now.Add(-time.Hour+time.Second)), stats: []entity.DishViewStats{first, leader}, want: 1, skipStats: true},
		{name: "use current while another request updates", current: previous(1, now.Add(-time.Hour)), stats: []entity.DishViewStats{first, leader}, want: 1, lockBusy: true},
		{name: "replace after one hour", current: previous(1, now.Add(-time.Hour)), stats: []entity.DishViewStats{first, leader}, want: 2, save: true},
		{name: "keep timestamp when leader is unchanged", current: previous(2, now.Add(-2*time.Hour)), stats: []entity.DishViewStats{first, leader}, want: 2},
		{name: "replace hidden current dish immediately", current: previous(3, now.Add(-time.Minute)), stats: []entity.DishViewStats{first, leader, stopped}, want: 2, save: true},
		{name: "clear previous day without visible candidates", current: previous(3, start.Add(-time.Minute)), stats: []entity.DishViewStats{stopped}, clear: true},
		{name: "last view breaks tie", stats: []entity.DishViewStats{first, views(2, 4, 10, -2*time.Hour, -10*time.Minute)}, want: 2, save: true},
		{name: "last event id breaks equal timestamps", stats: []entity.DishViewStats{first, views(2, 4, 10, -2*time.Hour, -15*time.Minute)}, want: 2, save: true},
		{name: "dish id is final tie breaker", stats: []entity.DishViewStats{views(2, 4, 9, -2*time.Hour, -15*time.Minute), first}, want: 1, save: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := &testRepository{current: tc.current, stats: tc.stats, lockBusy: tc.lockBusy}
			got, err := New(repo).selectDishDay(t.Context(), visible, now)
			if err != nil || got != tc.want {
				t.Fatalf("dish of day = %d, err = %v, want %d", got, err, tc.want)
			}
			if tc.skipStats && !repo.from.IsZero() || !tc.skipStats && (!repo.from.Equal(start) || !repo.until.Equal(now)) {
				t.Fatalf("view interval = %v to %v, want %v to %v", repo.from, repo.until, start, now)
			}
			if (repo.saved != nil) != tc.save || repo.cleared != tc.clear {
				t.Fatalf("saved = %+v, cleared = %v, want save=%v clear=%v", repo.saved, repo.cleared, tc.save, tc.clear)
			}
			if tc.save && (repo.saved.DishID != tc.want || !repo.saved.SelectedAt.Equal(now)) {
				t.Fatalf("saved selection = %+v", repo.saved)
			}
		})
	}
}

func TestHomeShowsDistinctSignatureAndNewDishes(t *testing.T) {
	now := time.Now()
	recent, newer := now.Add(-2*time.Hour), now.Add(-time.Hour)
	old := now.AddDate(0, -4, 0)
	stopped := now.Add(time.Hour)
	archived := true
	repo := &testRepository{dishes: []entity.Dish{
		{ID: 1, CreatedAt: &recent, SignatureSince: &newer},
		{ID: 2, CreatedAt: &old, SignatureSince: &recent},
		{ID: 3, CreatedAt: &recent},
		{ID: 4, CreatedAt: &newer},
		{ID: 5, CreatedAt: &old},
		{ID: 6, CreatedAt: &newer, StoppedUntil: &stopped},
		{ID: 7, CreatedAt: &newer, IsArchived: &archived},
	}}
	got, err := New(repo).Home(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	ids := func(dishes []entity.Dish) []int64 {
		result := make([]int64, 0, len(dishes))
		for _, d := range dishes {
			result = append(result, d.ID)
		}
		return result
	}
	if got.DishOfDay != nil || !slices.Equal(ids(got.SignatureDishes), []int64{2, 1}) || !slices.Equal(ids(got.NewDishes), []int64{4, 3}) {
		t.Fatalf("unexpected homepage: signature=%v new=%v day=%+v", ids(got.SignatureDishes), ids(got.NewDishes), got.DishOfDay)
	}
}

func TestMonthsBeforeClampsToLastDay(t *testing.T) {
	now := time.Date(2026, time.May, 31, 12, 0, 0, 0, time.UTC)
	want := time.Date(2026, time.February, 28, 12, 0, 0, 0, time.UTC)
	if got := monthsBefore(now, 3); !got.Equal(want) {
		t.Fatalf("cutoff = %v, want %v", got, want)
	}
}

func TestDishDayAtMoscowMidnight(t *testing.T) {
	midnight := time.Date(2026, 12, 6, 21, 0, 0, 0, time.UTC)
	previous := entity.DishDaySelection{DishID: 1, SelectedAt: midnight.Add(-time.Minute)}
	visible := []entity.Dish{{ID: 1}, {ID: 2}}
	for _, tc := range []struct {
		name    string
		now     time.Time
		stats   []entity.DishViewStats
		want    int64
		cleared bool
	}{
		{name: "last minute of previous day", now: midnight.Add(-time.Second), want: 1},
		{name: "midnight resets even within display hour", now: midnight, cleared: true},
		{name: "first view of new day", now: midnight.Add(59 * time.Minute), stats: []entity.DishViewStats{{DishID: 2, Count: 1, FirstView: midnight, LastView: midnight, LastID: 1}}, cleared: true},
		{name: "new day after first hour", now: midnight.Add(time.Hour), stats: []entity.DishViewStats{{DishID: 2, Count: 1, FirstView: midnight, LastView: midnight, LastID: 1}}, want: 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := &testRepository{current: &previous, stats: tc.stats}
			got, err := New(repo).selectDishDay(t.Context(), visible, tc.now)
			if err != nil || got != tc.want || repo.cleared != tc.cleared {
				t.Fatalf("selection=%d cleared=%v err=%v, want %d/%v", got, repo.cleared, err, tc.want, tc.cleared)
			}
			if !tc.now.Before(midnight) && (!repo.from.Equal(midnight) || !repo.until.Equal(tc.now)) {
				t.Fatalf("statistics interval=%v to %v", repo.from, repo.until)
			}
			if tc.want == 2 && (repo.saved == nil || repo.saved.DishID != 2 || !repo.saved.SelectedAt.Equal(tc.now)) {
				t.Fatalf("new day selection was not saved: %+v", repo.saved)
			}
		})
	}
}
