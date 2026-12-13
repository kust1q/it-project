package dishrules

import (
	"cmp"
	"math"
	"math/big"
	"slices"
	"time"

	"project/internal/domain/entity"
)

func Visible(d entity.Dish, now time.Time) bool {
	return (d.IsArchived == nil || !*d.IsArchived) && !Stopped(d, now)
}

func Stopped(d entity.Dish, now time.Time) bool {
	return d.StoppedUntil != nil && d.StoppedUntil.After(now)
}

func Price(d *entity.Dish, now time.Time) {
	if d.Price == nil {
		return
	}
	price := new(big.Rat).SetInt64(int64(math.Round(*d.Price * 100)))
	active := d.Promotions[:0]
	for _, promotion := range d.Promotions {
		if !promotion.IsEnabled || now.Before(promotion.StartsAt) || !now.Before(promotion.EndsAt) {
			continue
		}
		active = append(active, promotion)
		discount := int64(math.Round(promotion.DiscountPercent * 100))
		price.Mul(price, big.NewRat(10_000-discount, 10_000))
	}
	d.Promotions = active
	price.Add(price, big.NewRat(1, 2))
	cents := new(big.Int).Quo(price.Num(), price.Denom())
	d.FinalPrice = float64(cents.Int64()) / 100
}

func Public(d *entity.Dish) {
	d.IsArchived, d.StoppedUntil, d.CreatedAt, d.SignatureSince, d.ManualNutrition = nil, nil, nil, nil, nil
}

func Page(dishes []entity.Dish, filter entity.DishFilter, finalPrice bool) []entity.Dish {
	slices.SortStableFunc(dishes, func(a, b entity.Dish) int {
		var order int
		switch filter.Sort {
		case "name":
			order = cmp.Compare(*a.Name, *b.Name)
		case "-name":
			order = cmp.Compare(*b.Name, *a.Name)
		case "price", "-price":
			left, right := *a.Price, *b.Price
			if finalPrice {
				left, right = a.FinalPrice, b.FinalPrice
			}
			order = cmp.Compare(left, right)
			if filter.Sort == "-price" {
				order = -order
			}
		case "newest":
			order = b.CreatedAt.Compare(*a.CreatedAt)
		}
		if order == 0 {
			return cmp.Compare(a.ID, b.ID)
		}
		return order
	})
	start := (filter.Page - 1) * filter.Limit
	if start >= len(dishes) {
		return []entity.Dish{}
	}
	return dishes[start : start+min(filter.Limit, len(dishes)-start)]
}

func MoscowDay(now time.Time) time.Time {
	local := now.In(time.FixedZone("MSK", 3*60*60))
	return time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, local.Location())
}
