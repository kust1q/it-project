package handler

import (
	"log/slog"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"project/internal/api/reportexport"
)

func TestRespondReport(t *testing.T) {
	h := &Handler{logger: slog.Default()}

	tests := []struct {
		query string
		code  int
		ext   string
	}{
		{"", 200, ""},
		{"?format=json", 200, ""},
		{"?format=", 400, ""},
		{"?format=pdf", 400, ""},
		{"?format=CSV", 200, "csv"},
		{"?format=xlsx", 200, "xlsx"},
		{"?format=ods", 200, "ods"},
		{"?format=csv&bad=1", 500, ""},
	}

	for _, tt := range tests {
		t.Run("report"+tt.query, func(t *testing.T) {
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)

			c.Request = httptest.NewRequest(
				"GET",
				"/report"+tt.query,
				nil,
			)

			built := false

			format, ok := reportFormat(c)
			if ok {
				h.respondReport(
					c,
					format,
					"views",
					gin.H{"views": 5},
					func() (reportexport.Table, error) {
						built = true

						if c.Query("bad") == "1" {
							return reportexport.Table{}, nil
						}

						return reportexport.Table{
							Headers: []string{"views"},
							Rows:    [][]any{{5}},
						}, nil
					},
				)
			}

			if w.Code != tt.code || w.Body.Len() == 0 {
				t.Fatalf(
					"status %d, bytes %d",
					w.Code,
					w.Body.Len(),
				)
			}

			if built != (tt.ext != "" || tt.code == 500) {
				t.Fatal("unexpected table construction")
			}

			got := w.Header().Get("Content-Disposition")

			if tt.ext == "" {
				if got != "" ||
					!strings.HasPrefix(
						w.Header().Get("Content-Type"),
						"application/json",
					) {
					t.Fatal(w.Header())
				}

				if tt.code == 200 &&
					w.Body.String() != `{"views":5}` {
					t.Fatal(w.Body.String())
				}
			} else if got != "attachment; filename=views."+tt.ext {
				t.Fatal(got)
			}
		})
	}
}
