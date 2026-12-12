package handler

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/jmoiron/sqlx"

	"project/internal/config"
	"project/internal/repository/postgres"
	"project/internal/services/analytics"
)

func reportTestRouter(t *testing.T) http.Handler {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set; use a migrated test database")
	}

	db, err := sqlx.ConnectContext(t.Context(), "postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })

	return New(Dependencies{
		Admin:     catalogTestAdmin{id: 1},
		Analytics: analytics.New(postgres.NewRepository(db)),
	}, config.AdminConfig{}, slog.Default()).InitRouters()
}

func requestReport(t *testing.T, router http.Handler, path string, auth bool, status int) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest("GET", "/api/v1/admin/reports/"+path, nil).WithContext(t.Context())
	if auth {
		req.AddCookie(&http.Cookie{Name: sessionCookie, Value: "test"})
	}
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != status {
		t.Fatalf("%s: got %d, want %d", path, w.Code, status)
	}
	return w
}

func TestReportsIntegration(t *testing.T) {
	router := reportTestRouter(t)
	reports := []string{"views", "popularity", "menu-composition", "allergens", "ingredients", "audit"}
	formats := map[string]string{
		"csv":  "text/csv; charset=utf-8",
		"xlsx": "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
		"ods":  "application/vnd.oasis.opendocument.spreadsheet",
	}
	for _, name := range reports {
		t.Run(name, func(t *testing.T) {
			requestReport(t, router, name, false, 401)
			for _, q := range []string{"?format=", "?format=pdf"} {
				requestReport(t, router, name+q, true, 400)
			}

			key := "items"
			if name == "views" {
				key = "periods"
			}
			for _, q := range []string{"", "?format=json"} {
				w := requestReport(t, router, name+q, true, 200)
				if !strings.HasPrefix(w.Header().Get("Content-Type"), "application/json") || w.Header().Get("Content-Disposition") != "" {
					t.Fatal(w.Header())
				}
				var body map[string]json.RawMessage
				if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
					t.Fatal(err)
				}
				if _, ok := body[key]; !ok {
					t.Fatalf("missing %s", key)
				}
			}

			for ext, mime := range formats {
				t.Run(ext, func(t *testing.T) {
					path := name + "?format=" + ext
					requestReport(t, router, path, false, 401)
					w := requestReport(t, router, path, true, 200)
					if got := w.Header().Get("Content-Type"); got != mime {
						t.Fatalf("unexpected MIME type %q", got)
					}
					want := "attachment; filename=" + name + "." + ext
					if got := w.Header().Get("Content-Disposition"); got != want {
						t.Fatalf("unexpected disposition %q", got)
					}
					prefix := []byte("PK\x03\x04")
					if ext == "csv" {
						prefix = []byte{0xEF, 0xBB, 0xBF}
					}
					if !bytes.HasPrefix(w.Body.Bytes(), prefix) {
						t.Fatal("unexpected file signature")
					}
				})
			}
		})
	}
}
