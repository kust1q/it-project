package reportexport

import (
	"bytes"
	"math"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"
)

func openXLSX(t *testing.T, table Table) *excelize.File {
	t.Helper()

	file, err := ExportXLSX(table)
	if err != nil {
		t.Fatalf("ExportXLSX: %v", err)
	}

	if file.ContentType != "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet" {
		t.Fatalf("unexpected content type: %s", file.ContentType)
	}

	if file.Extension != "xlsx" {
		t.Fatalf("unexpected extension: %s", file.Extension)
	}

	if len(file.Data) == 0 {
		t.Fatal("empty XLSX file")
	}

	book, err := excelize.OpenReader(bytes.NewReader(file.Data))
	if err != nil {
		t.Fatalf("open XLSX: %v", err)
	}

	t.Cleanup(func() {
		if err := book.Close(); err != nil {
			t.Errorf("close XLSX: %v", err)
		}
	})

	return book
}

func TestExportXLSX(t *testing.T) {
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

	book := openXLSX(t, table)
	sheet := book.GetSheetName(0)

	expected := map[string]string{
		"A1": "Название",
		"B1": "Цена",
		"C1": "Просмотры",
		"D1": "Активно",
		"E1": "Примечание",
		"A2": "Борщ",
		"B2": "350.5",
		"C2": "120",
		"D2": "1",
		"E2": "",
		"A3": "Суп; дня",
		"B3": "250",
		"C3": "0",
		"D3": "0",
		"E3": "Нет в наличии",
		"A4": "Салат \"Цезарь\"",
		"B4": "420.75",
		"C4": "15",
		"D4": "1",
		"E4": "Первая\nВторая",
	}

	for cell, want := range expected {
		got, err := book.GetCellValue(
			sheet,
			cell,
			excelize.Options{RawCellValue: true},
		)
		if err != nil {
			t.Fatalf("read cell %s: %v", cell, err)
		}

		if got != want {
			t.Errorf(
				"cell %s: got %q, want %q",
				cell,
				got,
				want,
			)
		}
	}
}

func TestExportXLSXCellTypes(t *testing.T) {
	table := Table{
		Headers: []string{"Text", "Integer", "Float", "Bool", "Empty"},
		Rows: [][]any{
			{"Борщ", int64(150), 350.75, true, nil},
		},
	}

	book := openXLSX(t, table)
	sheet := book.GetSheetName(0)

	for _, cell := range []string{"B2", "C2"} {
		cellType, err := book.GetCellType(sheet, cell)
		if err != nil {
			t.Fatalf("get cell type %s: %v", cell, err)
		}

		if cellType != excelize.CellTypeNumber &&
			cellType != excelize.CellTypeUnset {
			t.Errorf("cell %s must be numeric", cell)
		}
	}

	expected := map[string]excelize.CellType{
		"A2": excelize.CellTypeSharedString,
		"D2": excelize.CellTypeBool,
		"E2": excelize.CellTypeUnset,
	}

	for cell, want := range expected {
		got, err := book.GetCellType(sheet, cell)
		if err != nil {
			t.Fatalf("get cell type %s: %v", cell, err)
		}

		if got != want {
			t.Errorf(
				"cell %s: got type %v, want %v",
				cell,
				got,
				want,
			)
		}
	}
}

func TestExportXLSXFormulaInjection(t *testing.T) {
	values := []string{
		"=1+1",
		"+123",
		"-50",
		"@SUM(A1)",
		"   =1+1",
		"\t=1+1",
		"＝1+1",
	}

	table := Table{
		Headers: []string{"=1+1"},
	}

	for _, value := range values {
		table.Rows = append(table.Rows, []any{value})
	}

	book := openXLSX(t, table)
	sheet := book.GetSheetName(0)

	expected := append([]string{"=1+1"}, values...)

	for i, want := range expected {
		cell, err := excelize.CoordinatesToCellName(1, i+1)
		if err != nil {
			t.Fatal(err)
		}

		formula, err := book.GetCellFormula(sheet, cell)
		if err != nil {
			t.Fatalf("read formula %s: %v", cell, err)
		}

		if formula != "" {
			t.Errorf("unexpected formula in cell %s: %s", cell, formula)
		}

		got, err := book.GetCellValue(sheet, cell)
		if err != nil {
			t.Fatalf("read cell %s: %v", cell, err)
		}

		if got != want {
			t.Errorf("cell %s: got %q, want %q", cell, got, want)
		}
	}
}

func TestExportXLSXLargeIntegers(t *testing.T) {
	table := Table{
		Headers: []string{"ID"},
		Rows: [][]any{
			{int64(9223372036854775807)},
			{int64(-9223372036854775808)},
			{int64(999999999999999)},
			{int64(1000000000000000)},
		},
	}

	book := openXLSX(t, table)
	sheet := book.GetSheetName(0)

	expected := map[string]string{
		"A2": "9223372036854775807",
		"A3": "-9223372036854775808",
		"A4": "999999999999999",
		"A5": "1000000000000000",
	}

	for cell, want := range expected {
		got, err := book.GetCellValue(
			sheet,
			cell,
			excelize.Options{RawCellValue: true},
		)
		if err != nil {
			t.Fatalf("read cell %s: %v", cell, err)
		}

		if got != want {
			t.Errorf("cell %s: got %q, want %q", cell, got, want)
		}
	}

	for _, cell := range []string{"A2", "A3", "A5"} {
		cellType, err := book.GetCellType(sheet, cell)
		if err != nil {
			t.Fatal(err)
		}

		if cellType != excelize.CellTypeSharedString {
			t.Errorf("large integer in %s must be stored as text", cell)
		}
	}
}

func TestExportXLSXEmptyReport(t *testing.T) {
	table := Table{
		Headers: []string{"Название", "Просмотры"},
	}

	book := openXLSX(t, table)
	sheet := book.GetSheetName(0)

	rows, err := book.GetRows(sheet)
	if err != nil {
		t.Fatalf("read rows: %v", err)
	}

	if len(rows) != 1 {
		t.Fatalf("expected one header row, got %d", len(rows))
	}

	if len(rows[0]) != 2 ||
		rows[0][0] != "Название" ||
		rows[0][1] != "Просмотры" {
		t.Fatalf("unexpected headers: %v", rows[0])
	}
}

func TestExportXLSXTextLimit(t *testing.T) {
	value := strings.Repeat("Я", 32767)

	table := Table{
		Headers: []string{"Описание"},
		Rows:    [][]any{{value}},
	}

	book := openXLSX(t, table)
	sheet := book.GetSheetName(0)

	got, err := book.GetCellValue(sheet, "A2")
	if err != nil {
		t.Fatal(err)
	}

	if got != value {
		t.Fatal("text at maximum length was changed")
	}
}

func TestExportXLSXInvalidTable(t *testing.T) {
	headers := make([]string, 16385)
	for i := range headers {
		headers[i] = "Column"
	}

	tests := []struct {
		name  string
		table Table
	}{
		{
			name:  "missing headers",
			table: Table{},
		},
		{
			name: "invalid row length",
			table: Table{
				Headers: []string{"A", "B"},
				Rows:    [][]any{{1}},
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
			name: "infinity",
			table: Table{
				Headers: []string{"A"},
				Rows:    [][]any{{math.Inf(1)}},
			},
		},
		{
			name: "too many columns",
			table: Table{
				Headers: headers,
			},
		},
		{
			name: "text exceeds limit",
			table: Table{
				Headers: []string{"A"},
				Rows:    [][]any{{strings.Repeat("Я", 32768)}},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			file, err := ExportXLSX(tt.table)

			if err == nil {
				t.Fatal("expected an error")
			}

			if len(file.Data) != 0 {
				t.Fatal("invalid table must not produce a file")
			}
		})
	}
}
