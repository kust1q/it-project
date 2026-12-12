package reportexport

import (
	"bytes"
	"encoding/csv"
	"math"
	"reflect"
	"testing"
	"unicode/utf8"
)

func readCSV(t *testing.T, file File) [][]string {
	t.Helper()

	bom := []byte{0xEF, 0xBB, 0xBF}

	if !bytes.HasPrefix(file.Data, bom) {
		t.Fatal("CSV must start with UTF-8 BOM")
	}

	if !utf8.Valid(file.Data) {
		t.Fatal("CSV contains invalid UTF-8")
	}

	reader := csv.NewReader(bytes.NewReader(file.Data[len(bom):]))
	reader.Comma = ';'

	records, err := reader.ReadAll()
	if err != nil {
		t.Fatalf("read CSV: %v", err)
	}

	return records
}

func TestExportCSV(t *testing.T) {
	table := Table{
		Headers: []string{
			"Название",
			"Цена",
			"Просмотры",
			"Активно",
			"Примечание",
		},
		Rows: [][]any{
			{"Борщ", 350.50, int64(120), true, nil},
			{"Суп; дня", 250, int64(0), false, "Нет в наличии"},
			{"Салат \"Цезарь\"", 420.75, int64(15), true, "Первая\nВторая"},
		},
	}

	file, err := ExportCSV(table)
	if err != nil {
		t.Fatalf("ExportCSV: %v", err)
	}

	if file.ContentType != "text/csv; charset=utf-8" {
		t.Fatalf("unexpected content type: %s", file.ContentType)
	}

	if file.Extension != "csv" {
		t.Fatalf("unexpected extension: %s", file.Extension)
	}

	got := readCSV(t, file)

	want := [][]string{
		{"Название", "Цена", "Просмотры", "Активно", "Примечание"},
		{"Борщ", "350.5", "120", "true", ""},
		{"Суп; дня", "250", "0", "false", "Нет в наличии"},
		{"Салат \"Цезарь\"", "420.75", "15", "true", "Первая\nВторая"},
	}

	if !reflect.DeepEqual(got, want) {
		t.Fatalf("unexpected CSV:\ngot: %v\nwant: %v", got, want)
	}
}

func TestExportCSVFormulaInjection(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{"equals", "=1+1", "'=1+1"},
		{"plus", "+123", "'+123"},
		{"minus", "-50", "'-50"},
		{"at", "@SUM(A1)", "'@SUM(A1)"},
		{"leading spaces", "   =1+1", "'   =1+1"},
		{"tab", "\tvalue", "'\tvalue"},
		{"carriage return", "\rvalue", "'\rvalue"},
		{"line feed", "\nvalue", "'\nvalue"},
		{"zero width space", "\u200b=1", "'\u200b=1"},
		{"fullwidth equals", "＝1+1", "'＝1+1"},
		{"normal text", "Борщ", "Борщ"},
		{"empty text", "", ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			table := Table{
				Headers: []string{"Название", "Изменение"},
				Rows: [][]any{
					{tt.in, -50},
				},
			}

			file, err := ExportCSV(table)
			if err != nil {
				t.Fatalf("ExportCSV: %v", err)
			}

			got := readCSV(t, file)

			want := [][]string{
				{"Название", "Изменение"},
				{tt.want, "-50"},
			}

			if !reflect.DeepEqual(got, want) {
				t.Fatalf("got %q, want %q", got, want)
			}
		})
	}
}

func TestExportCSVUnsafeHeaders(t *testing.T) {
	table := Table{
		Headers: []string{"=1+1", "@value"},
	}

	file, err := ExportCSV(table)
	if err != nil {
		t.Fatalf("ExportCSV: %v", err)
	}

	got := readCSV(t, file)

	want := [][]string{
		{"'=1+1", "'@value"},
	}

	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestExportCSVEmptyReport(t *testing.T) {
	table := Table{
		Headers: []string{"Название", "Просмотры"},
	}

	file, err := ExportCSV(table)
	if err != nil {
		t.Fatalf("ExportCSV: %v", err)
	}

	got := readCSV(t, file)

	want := [][]string{
		{"Название", "Просмотры"},
	}

	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestExportCSVInvalidTable(t *testing.T) {
	tests := []struct {
		name  string
		table Table
	}{
		{
			name:  "missing headers",
			table: Table{},
		},
		{
			name: "empty header",
			table: Table{
				Headers: []string{""},
			},
		},
		{
			name: "too few cells",
			table: Table{
				Headers: []string{"A", "B"},
				Rows:    [][]any{{1}},
			},
		},
		{
			name: "too many cells",
			table: Table{
				Headers: []string{"A"},
				Rows:    [][]any{{1, 2}},
			},
		},
		{
			name: "unsupported type",
			table: Table{
				Headers: []string{"A"},
				Rows:    [][]any{{[]int{1, 2}}},
			},
		},
		{
			name: "NaN",
			table: Table{
				Headers: []string{"A"},
				Rows:    [][]any{{math.NaN()}},
			},
		},
		{
			name: "positive infinity",
			table: Table{
				Headers: []string{"A"},
				Rows:    [][]any{{math.Inf(1)}},
			},
		},
		{
			name: "negative infinity",
			table: Table{
				Headers: []string{"A"},
				Rows:    [][]any{{math.Inf(-1)}},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			file, err := ExportCSV(tt.table)

			if err == nil {
				t.Fatal("expected an error")
			}

			if len(file.Data) != 0 {
				t.Fatal("invalid table must not produce a file")
			}
		})
	}
}
