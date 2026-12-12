package reportexport

import "testing"

func TestParseFormat(t *testing.T) {
	tests := []struct {
		name string
		raw  string
		want Format
		ok   bool
	}{
		{"json", "json", FormatJSON, true},
		{"csv", "csv", FormatCSV, true},
		{"xlsx", "xlsx", FormatXLSX, true},
		{"ods", "ods", FormatODS, true},
		{"uppercase", "CSV", FormatCSV, true},
		{"mixed case", "XlSx", FormatXLSX, true},
		{"spaces", "  ods  ", FormatODS, true},
		{"empty", "", "", false},
		{"whitespace", "   ", "", false},
		{"unknown", "pdf", "", false},
		{"multiple formats", "csv,xlsx", "", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := ParseFormat(tt.raw)

			if got != tt.want || ok != tt.ok {
				t.Fatalf(
					"ParseFormat(%q) = (%q, %v), want (%q, %v)",
					tt.raw,
					got,
					ok,
					tt.want,
					tt.ok,
				)
			}
		})
	}
}
