package reportexport

import "testing"

func TestExport(t *testing.T) {
	table := Table{
		Headers: []string{"Блюдо", "Просмотры"},
		Rows:    [][]any{{"Борщ", int64(120)}},
	}

	tests := []struct {
		format Format
		mime   string
	}{
		{FormatCSV, "text/csv; charset=utf-8"},
		{FormatXLSX, xlsxContentType},
		{FormatODS, odsContentType},
	}

	for _, tt := range tests {
		t.Run(string(tt.format), func(t *testing.T) {
			file, err := Export(tt.format, table)
			if err != nil {
				t.Fatal(err)
			}

			if file.Extension != string(tt.format) ||
				file.ContentType != tt.mime ||
				len(file.Data) == 0 {
				t.Fatalf(
					"unexpected file: %s, %s, %d bytes",
					file.Extension,
					file.ContentType,
					len(file.Data),
				)
			}

			if _, err := Export(tt.format, Table{}); err == nil {
				t.Fatal("expected invalid table error")
			}
		})
	}
}

func TestExportUnsupportedFormat(t *testing.T) {
	table := Table{
		Headers: []string{"Блюдо"},
	}

	for _, format := range []Format{FormatJSON, "", "pdf"} {
		file, err := Export(format, table)

		if err == nil || len(file.Data) != 0 {
			t.Errorf(
				"expected no file and an error for %q",
				format,
			)
		}
	}
}
