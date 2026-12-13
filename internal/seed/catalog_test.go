package seed

import "testing"

func TestLoadCatalog(t *testing.T) {
	c, err := LoadCatalog()
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Categories) != 12 || len(c.Allergens) != 14 || len(c.Ingredients) != 160 || len(c.Dishes) != 120 {
		t.Fatalf("unexpected catalog sizes: categories=%d allergens=%d ingredients=%d dishes=%d", len(c.Categories), len(c.Allergens), len(c.Ingredients), len(c.Dishes))
	}
}

func TestDecodeSourceRejectsInvalidJSON(t *testing.T) {
	for _, input := range []string{`[{"code":"a","typo":"bad"}]`, `[] []`, `[{`, `[] trailing`} {
		var categories []Category
		if err := decodeSource([]byte(input), &categories); err == nil {
			t.Errorf("accepted input %q", input)
		}
	}
}
