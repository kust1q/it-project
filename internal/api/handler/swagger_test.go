package handler

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"project/internal/config"
)

func TestSwagger(t *testing.T) {
	router := New(Dependencies{}, config.AdminConfig{}, slog.Default()).InitRouters()
	request := func(path string, status int, contentType string) *httptest.ResponseRecorder {
		t.Helper()
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		if w.Code != status || !strings.Contains(w.Header().Get("Content-Type"), contentType) {
			t.Fatalf("%s: got status %d and content type %q", path, w.Code, w.Header().Get("Content-Type"))
		}
		return w
	}

	redirect := request("/swagger", http.StatusTemporaryRedirect, "")
	if redirect.Header().Get("Location") != "/swagger/index.html" {
		t.Fatalf("unexpected Swagger redirect: %s", redirect.Header().Get("Location"))
	}
	page := request("/swagger/index.html", http.StatusOK, "text/html")
	if !strings.Contains(page.Body.String(), "./doc.json") {
		t.Fatal("Swagger UI does not load the local API document")
	}
	request("/swagger/swagger-ui.css", http.StatusOK, "text/css")
	request("/swagger/swagger-ui-bundle.js", http.StatusOK, "javascript")

	document := request("/swagger/doc.json", http.StatusOK, "application/json")
	var spec struct {
		Paths map[string]map[string]json.RawMessage `json:"paths"`
	}
	if err := json.Unmarshal(document.Body.Bytes(), &spec); err != nil {
		t.Fatal(err)
	}
	pathParam := regexp.MustCompile(`:([a-zA-Z0-9_]+)`)
	for _, route := range router.Routes() {
		if strings.HasPrefix(route.Path, "/swagger") {
			continue
		}
		path := pathParam.ReplaceAllString(route.Path, "{$1}")
		if len(spec.Paths[path][strings.ToLower(route.Method)]) == 0 {
			t.Errorf("%s %s is missing from the Swagger document", route.Method, path)
		}
	}
}
