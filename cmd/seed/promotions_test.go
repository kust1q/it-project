package main

import (
	"context"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"

	"project/internal/domain/entity"
	"project/internal/repository/postgres"
	"project/internal/seed"
	"project/internal/services/dishrules"
)

func TestSeedPromotionValidation(t *testing.T) {
	c, err := seed.LoadCatalog()
	if err != nil {
		t.Fatal(err)
	}
	offers := seed.Promotions(time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC))
	if err := seed.ValidatePromotions(offers, c.Dishes); err != nil {
		t.Fatal(err)
	}
	for name, change := range map[string]func(*seed.Promotion){
		"zero":           func(p *seed.Promotion) { p.DiscountPercent = 0 },
		"full":           func(p *seed.Promotion) { p.DiscountPercent = 100 },
		"precision":      func(p *seed.Promotion) { p.DiscountPercent = 1.234 },
		"period":         func(p *seed.Promotion) { p.EndsAt = p.StartsAt },
		"empty":          func(p *seed.Promotion) { p.DishCodes = nil },
		"all_with_links": func(p *seed.Promotion) { p.All = true },
		"unknown":        func(p *seed.Promotion) { p.DishCodes = []string{"unknown"} },
		"duplicate":      func(p *seed.Promotion) { p.DishCodes = []string{"soup_01", "soup_01"} },
	} {
		p := offers[1]
		change(&p)
		if seed.ValidatePromotions([]seed.Promotion{p}, c.Dishes) == nil {
			t.Errorf("accepted %s", name)
		}
	}
}

func checkSeedPromotions(t *testing.T, ctx context.Context, db *sqlx.DB, repo *postgres.PostgresRepository, c seed.Catalog, base time.Time) {
	t.Helper()
	byCode := map[string]string{}
	for _, d := range c.Dishes {
		byCode[d.Code] = d.Name
	}
	for _, p := range seed.Promotions(base) {
		var id int64
		err := db.GetContext(ctx, &id, `SELECT id FROM promotions WHERE name=$1 AND discount_percent=$2 AND starts_at=$3 AND ends_at=$4 AND is_enabled=$5 AND applies_to_all=$6`, p.Name, p.DiscountPercent, p.StartsAt, p.EndsAt, p.Enabled, p.All)
		if err != nil {
			t.Fatalf("%s: %v", p.Name, err)
		}
		var names []string
		if err := db.SelectContext(ctx, &names, `SELECT d.name FROM promotion_dishes pd JOIN dishes d ON d.id=pd.dish_id WHERE pd.promotion_id=$1`, id); err != nil {
			t.Fatal(err)
		}
		expected := map[string]bool{}
		for _, code := range p.DishCodes {
			expected[byCode[code]] = true
		}
		if len(names) != len(expected) {
			t.Fatalf("%s: links %v", p.Name, names)
		}
		for _, name := range names {
			if !expected[name] {
				t.Fatalf("%s: unexpected dish %s", p.Name, name)
			}
		}
	}
	for _, tc := range []struct {
		code   string
		at     time.Time
		active int
		price  float64
	}{
		{"breakfast_01", base.Add(-time.Microsecond), 1, 370.50},
		{"breakfast_01", base, 2, 333.45},
		{"breakfast_01", base.AddDate(0, 0, 14), 1, 370.50},
		{"dessert_01", base, 2, 407.31},
		{"soup_01", base, 1, 513},
		{"soup_01", base.AddDate(0, 0, 31), 1, 459},
		{"pasta_01", base.Add(-time.Microsecond), 2, 509.20},
		{"pasta_01", base, 1, 636.50},
		{"warm_01", base, 1, 180.50},
		{"cold_01", base.AddDate(0, 0, 30), 0, 890},
	} {
		var id int64
		var price float64
		if err := db.QueryRowContext(ctx, "SELECT id,price FROM dishes WHERE name=$1", byCode[tc.code]).Scan(&id, &price); err != nil {
			t.Fatal(err)
		}
		dishes := []entity.Dish{{ID: id, Price: &price}}
		if err := repo.LoadDishPromotions(ctx, dishes); err != nil {
			t.Fatal(err)
		}
		d := &dishes[0]
		dishrules.Price(d, tc.at)
		if len(d.Promotions) != tc.active || d.FinalPrice != tc.price {
			t.Errorf("%s at %v: got %d and %.2f, want %d and %.2f", tc.code, tc.at, len(d.Promotions), d.FinalPrice, tc.active, tc.price)
		}
	}
}
