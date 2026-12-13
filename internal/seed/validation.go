package seed

import (
	"fmt"
	"math"
	"strings"
)

const (
	maxMeasure = 99_999_999.99
	maxPrice   = 9_999_999_999.99
)

func validAmount(value, max float64) bool {
	return value >= 0 && value <= max && math.Round(value*100)/100 == value
}

func (i *Ingredient) UnmarshalJSON(data []byte) error {
	var raw struct {
		Code          string   `json:"code"`
		Name          string   `json:"name"`
		Calories      *float64 `json:"calories"`
		Protein       *float64 `json:"protein"`
		Fat           *float64 `json:"fat"`
		Carbohydrates *float64 `json:"carbohydrates"`
		Allergens     []string `json:"allergens"`
	}
	if err := decodeSource(data, &raw); err != nil {
		return fmt.Errorf("ingredient %q: %w", raw.Code, err)
	}
	for _, field := range []struct {
		name  string
		value *float64
	}{
		{"calories", raw.Calories}, {"protein", raw.Protein}, {"fat", raw.Fat}, {"carbohydrates", raw.Carbohydrates},
	} {
		if field.value == nil {
			return fmt.Errorf("ingredient %q: missing or null %s", raw.Code, field.name)
		}
	}
	*i = Ingredient{Code: raw.Code, Name: raw.Name, Calories: *raw.Calories, Protein: *raw.Protein, Fat: *raw.Fat, Carbohydrates: *raw.Carbohydrates, Allergens: raw.Allergens}
	return nil
}

func indexEntries[T any](file string, rows []T, fields func(T) (string, string)) (map[string]int, error) {
	if len(rows) == 0 {
		return nil, fmt.Errorf("%s: empty catalog", file)
	}
	codes, names := make(map[string]int), make(map[string]int)
	for idx, row := range rows {
		code, name := fields(row)
		if code == "" || strings.TrimSpace(code) != code || strings.ContainsRune(code, 0) {
			return nil, fmt.Errorf("%s row %d: invalid code %q", file, idx+1, code)
		}
		if strings.TrimSpace(name) == "" || strings.ContainsRune(name, 0) {
			return nil, fmt.Errorf("%s row %d (%s): invalid name", file, idx+1, code)
		}
		if prev := codes[code]; prev != 0 {
			return nil, fmt.Errorf("%s row %d: duplicate code %q, first seen in row %d", file, idx+1, code, prev)
		}
		key := strings.ToLower(strings.TrimSpace(name))
		if prev := names[key]; prev != 0 {
			return nil, fmt.Errorf("%s row %d: duplicate name %q, first seen in row %d", file, idx+1, name, prev)
		}
		codes[code] = idx + 1
		names[key] = idx + 1
	}
	return codes, nil
}

func (c Catalog) Validate() error {
	categories, err := indexEntries("categories.json", c.Categories, func(v Category) (string, string) { return v.Code, v.Name })
	if err != nil {
		return err
	}
	allergens, err := indexEntries("allergens.json", c.Allergens, func(v Allergen) (string, string) { return v.Code, v.Name })
	if err != nil {
		return err
	}
	ingredients, err := indexEntries("ingredients.json", c.Ingredients, func(v Ingredient) (string, string) { return v.Code, v.Name })
	if err != nil {
		return err
	}
	if _, err = indexEntries("dishes.json", c.Dishes, func(v Dish) (string, string) { return v.Code, v.Name }); err != nil {
		return err
	}

	for idx, i := range c.Ingredients {
		for _, field := range []struct {
			name  string
			value float64
		}{
			{"calories", i.Calories}, {"protein", i.Protein}, {"fat", i.Fat}, {"carbohydrates", i.Carbohydrates},
		} {
			if !validAmount(field.value, maxMeasure) {
				return fmt.Errorf("ingredients.json row %d (%s): invalid %s %v, expected non-negative numeric(10,2)", idx+1, i.Code, field.name, field.value)
			}
		}
		seen := make(map[string]bool)
		for _, code := range i.Allergens {
			if allergens[code] == 0 {
				return fmt.Errorf("ingredients.json row %d (%s): unknown allergen %q", idx+1, i.Code, code)
			}
			if seen[code] {
				return fmt.Errorf("ingredients.json row %d (%s): duplicate allergen %q", idx+1, i.Code, code)
			}
			seen[code] = true
		}
	}

	for idx, d := range c.Dishes {
		if err := validateRecipe(d, categories, ingredients); err != nil {
			return fmt.Errorf("dishes.json row %d (%s): %w", idx+1, d.Code, err)
		}
	}
	return nil
}

func validateRecipe(d Dish, categories, ingredients map[string]int) error {
	if categories[d.Category] == 0 {
		return fmt.Errorf("unknown category %q", d.Category)
	}
	if d.Price <= 0 || !validAmount(d.Price, maxPrice) {
		return fmt.Errorf("invalid price %v, expected positive numeric(12,2)", d.Price)
	}
	if d.PortionWeight <= 0 || !validAmount(d.PortionWeight, maxMeasure) {
		return fmt.Errorf("invalid portion_weight %v", d.PortionWeight)
	}
	if len(d.Recipe) == 0 {
		return fmt.Errorf("empty recipe")
	}
	seen := make(map[string]bool)
	var sum int64
	for j, p := range d.Recipe {
		if ingredients[p.Ingredient] == 0 {
			return fmt.Errorf("recipe item %d: unknown ingredient %q", j+1, p.Ingredient)
		}
		if seen[p.Ingredient] {
			return fmt.Errorf("recipe item %d: duplicate ingredient %q", j+1, p.Ingredient)
		}
		seen[p.Ingredient] = true
		if p.Weight <= 0 || !validAmount(p.Weight, maxMeasure) {
			return fmt.Errorf("recipe item %d (%s): invalid weight %v", j+1, p.Ingredient, p.Weight)
		}
		sum += int64(math.Round(p.Weight * 100))
	}
	if sum != int64(math.Round(d.PortionWeight*100)) {
		return fmt.Errorf("recipe total %.2f g differs from portion_weight %.2f g", float64(sum)/100, d.PortionWeight)
	}
	return nil
}
