package docs

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"sync"

	"go.yaml.in/yaml/v3"
)

//go:embed swagger.html
var swaggerHTML []byte

//go:embed openapi.yml
var openAPI []byte

func SwaggerHTML() []byte {
	return swaggerHTML
}

func OpenAPIJSON() ([]byte, error) {
	return loadOpenAPIJSON()
}

var loadOpenAPIJSON = sync.OnceValues(func() ([]byte, error) {
	var spec map[string]any
	if err := yaml.Unmarshal(openAPI, &spec); err != nil {
		return nil, fmt.Errorf("docs.OpenAPIJSON.decode: %w", err)
	}
	data, err := json.Marshal(spec)
	if err != nil {
		return nil, fmt.Errorf("docs.OpenAPIJSON.encode: %w", err)
	}
	return data, nil
})
