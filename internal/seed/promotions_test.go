package seed

import (
	"testing"
	"time"
)

func TestSeedPromotionValidation(t *testing.T) {
	c, err := LoadCatalog()
	if err != nil {
		t.Fatal(err)
	}
	offers := Promotions(time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC))
	if err := ValidatePromotions(offers, c.Dishes); err != nil {
		t.Fatal(err)
	}
	for name, change := range map[string]func(*Promotion){
		"zero":           func(p *Promotion) { p.DiscountPercent = 0 },
		"full":           func(p *Promotion) { p.DiscountPercent = 100 },
		"precision":      func(p *Promotion) { p.DiscountPercent = 1.234 },
		"period":         func(p *Promotion) { p.EndsAt = p.StartsAt },
		"empty":          func(p *Promotion) { p.DishCodes = nil },
		"all_with_links": func(p *Promotion) { p.All = true },
		"unknown":        func(p *Promotion) { p.DishCodes = []string{"unknown"} },
		"duplicate":      func(p *Promotion) { p.DishCodes = []string{"soup_01", "soup_01"} },
	} {
		p := offers[1]
		change(&p)
		if ValidatePromotions([]Promotion{p}, c.Dishes) == nil {
			t.Errorf("accepted %s", name)
		}
	}
}
