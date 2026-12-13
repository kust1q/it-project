package seed

import (
	"bytes"
	"embed"
	"encoding/json"
	"fmt"
	"io"
)

//go:embed data/*.json
var catalogFiles embed.FS

func LoadCatalog() (Catalog, error) {
	var catalog Catalog
	sources := []struct {
		path   string
		target any
	}{
		{"data/categories.json", &catalog.Categories},
		{"data/allergens.json", &catalog.Allergens},
		{"data/ingredients.json", &catalog.Ingredients},
		{"data/dishes.json", &catalog.Dishes},
	}
	for _, source := range sources {
		data, err := catalogFiles.ReadFile(source.path)
		if err != nil {
			return Catalog{}, fmt.Errorf("seed.read %s: %w", source.path, err)
		}
		if err := decodeSource(data, source.target); err != nil {
			return Catalog{}, fmt.Errorf("seed.decode %s: %w", source.path, err)
		}
	}
	if err := catalog.Validate(); err != nil {
		return Catalog{}, fmt.Errorf("seed.validate: %w", err)
	}

	return catalog, nil
}

func decodeSource(data []byte, target any) error {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return err
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		if err != nil {
			return err
		}
		return fmt.Errorf("unexpected second JSON value")
	}
	return nil
}
