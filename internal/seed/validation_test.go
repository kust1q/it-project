package seed

import (
	"math"
	"strings"
	"testing"
)

func TestValidateCatalog(t *testing.T) {
	tests := []struct {
		name, want string
		change     func(*Catalog)
	}{
		{"empty categories", "categories.json", func(c *Catalog) { c.Categories = nil }},
		{"empty allergens", "allergens.json", func(c *Catalog) { c.Allergens = nil }},
		{"empty ingredients", "ingredients.json", func(c *Catalog) { c.Ingredients = nil }},
		{"empty dishes", "dishes.json", func(c *Catalog) { c.Dishes = nil }},
		{"blank code", "invalid code", func(c *Catalog) { c.Categories[0].Code = " " }},
		{"blank name", "invalid name", func(c *Catalog) { c.Ingredients[0].Name = "  " }},
		{"duplicate code", "duplicate code", func(c *Catalog) { c.Dishes[1].Code = c.Dishes[0].Code }},
		{"duplicate name", "duplicate name", func(c *Catalog) { c.Allergens[1].Name = " " + strings.ToUpper(c.Allergens[0].Name) }},
		{"negative calories", "calories", func(c *Catalog) { c.Ingredients[0].Calories = -1 }},
		{"nan protein", "protein", func(c *Catalog) { c.Ingredients[0].Protein = math.NaN() }},
		{"infinite fat", "fat", func(c *Catalog) { c.Ingredients[0].Fat = math.Inf(1) }},
		{"excess decimals", "carbohydrates", func(c *Catalog) { c.Ingredients[0].Carbohydrates = 0.001 }},
		{"unknown allergen", "unknown allergen", func(c *Catalog) { c.Ingredients[0].Allergens = []string{"missing"} }},
		{"duplicate allergen", "duplicate allergen", func(c *Catalog) { a := c.Allergens[0].Code; c.Ingredients[0].Allergens = []string{a, a} }},
		{"unknown category", "unknown category", func(c *Catalog) { c.Dishes[0].Category = "missing" }},
		{"zero price", "invalid price", func(c *Catalog) { c.Dishes[0].Price = 0 }},
		{"price overflow", "invalid price", func(c *Catalog) { c.Dishes[0].Price = 1e10 }},
		{"zero portion", "invalid portion_weight", func(c *Catalog) { c.Dishes[0].PortionWeight = 0 }},
		{"missing recipe", "empty recipe", func(c *Catalog) { c.Dishes[0].Recipe = nil }},
		{"unknown ingredient", "unknown ingredient", func(c *Catalog) { c.Dishes[0].Recipe[0].Ingredient = "missing" }},
		{"repeated ingredient", "duplicate ingredient", func(c *Catalog) { d := &c.Dishes[0]; d.Recipe = append(d.Recipe, d.Recipe[0]) }},
		{"zero weight", "invalid weight", func(c *Catalog) { c.Dishes[0].Recipe[0].Weight = 0 }},
		{"total differs", "recipe total", func(c *Catalog) { c.Dishes[0].PortionWeight++ }},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			c, err := LoadCatalog()
			if err != nil {
				t.Fatal(err)
			}
			tc.change(&c)
			if err := c.Validate(); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("got %v, want error containing %q", err, tc.want)
			}
		})
	}
}

func TestCatalogDecimalWeights(t *testing.T) {
	c, err := LoadCatalog()
	if err != nil {
		t.Fatal(err)
	}
	d := &c.Dishes[0]
	d.Price = maxPrice
	d.PortionWeight = 0.30
	d.Recipe = []RecipeItem{{Ingredient: c.Ingredients[0].Code, Weight: 0.10}, {Ingredient: c.Ingredients[1].Code, Weight: 0.20}}
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestCatalogNutritionFields(t *testing.T) {
	const water = `{"code":"water","name":"Вода","calories":0,"protein":0,"fat":0,"carbohydrates":0,"allergens":[]}`
	var item Ingredient
	if err := decodeSource([]byte(water), &item); err != nil {
		t.Fatal(err)
	}
	for _, raw := range []string{
		strings.Replace(water, `"fat":0,`, "", 1),
		strings.Replace(water, `"protein":0`, `"protein":null`, 1),
		strings.Replace(water, `"fat":0`, `"fat":0,"typo":42`, 1),
	} {
		if err := decodeSource([]byte(raw), &item); err == nil {
			t.Errorf("accepted %s", raw)
		}
	}
}
