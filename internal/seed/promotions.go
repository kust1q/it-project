package seed

import (
	"fmt"
	"strings"
	"time"

	"project/internal/domain/entity"
)

type Promotion struct {
	Name             string
	DiscountPercent  float64
	StartsAt, EndsAt time.Time
	Enabled, All     bool
	DishCodes        []string
}

func Promotions(base time.Time) []Promotion {
	day := func(n int) time.Time { return base.AddDate(0, 0, n) }
	return []Promotion{
		{Name: "Скидка на всё меню", DiscountPercent: 5, StartsAt: day(-7), EndsAt: day(30), Enabled: true, All: true},
		{Name: "Завтраки от шефа", DiscountPercent: 10, StartsAt: base, EndsAt: day(14), Enabled: true, DishCodes: []string{"breakfast_01", "breakfast_02"}},
		{Name: "Французские десерты", DiscountPercent: 12.5, StartsAt: day(-2), EndsAt: day(21), Enabled: true, DishCodes: []string{"dessert_01", "dessert_02"}},
		{Name: "Согревающие супы", DiscountPercent: 15, StartsAt: day(31), EndsAt: day(40), Enabled: true, DishCodes: []string{"soup_01", "soup_02"}},
		{Name: "Неделя пасты", DiscountPercent: 20, StartsAt: day(-7), EndsAt: base, Enabled: true, DishCodes: []string{"pasta_01", "pasta_02"}},
		{Name: "Кофейная пауза", DiscountPercent: 25, StartsAt: day(-3), EndsAt: day(15), Enabled: false, DishCodes: []string{"warm_01", "warm_02"}},
	}
}

func ValidatePromotions(offers []Promotion, dishes []Dish) error {
	if len(offers) == 0 {
		return fmt.Errorf("seed.promotions: no promotions")
	}
	known := make(map[string]bool, len(dishes))
	for _, d := range dishes {
		known[d.Code] = true
	}
	for i, p := range offers {
		if strings.TrimSpace(p.Name) == "" || strings.ContainsRune(p.Name, 0) || p.DiscountPercent <= 0 || p.DiscountPercent >= 100 || !entity.IsValidMeasuredValue(p.DiscountPercent) {
			return fmt.Errorf("seed.promotions row %d: invalid name or discount", i+1)
		}
		if p.StartsAt.IsZero() || p.EndsAt.IsZero() || !p.StartsAt.Round(time.Microsecond).Before(p.EndsAt.Round(time.Microsecond)) {
			return fmt.Errorf("seed.promotions row %d: invalid period", i+1)
		}
		if p.All != (len(p.DishCodes) == 0) {
			return fmt.Errorf("seed.promotions row %d: invalid scope", i+1)
		}
		seen := map[string]bool{}
		for _, code := range p.DishCodes {
			if !known[code] || seen[code] {
				return fmt.Errorf("seed.promotions row %d: unknown or duplicate dish %q", i+1, code)
			}
			seen[code] = true
		}
	}
	return nil
}
