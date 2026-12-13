package export

import (
	"errors"
	"fmt"
	"strconv"
	"unicode/utf8"

	"github.com/xuri/excelize/v2"
)

const (
	xlsxContentType = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
	XLSXMaxRows     = 1048576
	xlsxMaxColumns  = 16384
	xlsxMaxText     = 32767
	xlsxMaxInteger  = 999999999999999
)

var ErrXLSXRowLimit = errors.New("XLSX sheet has too many rows")

func ExportXLSX(table Table) (File, error) {
	return ExportXLSXWorkbook([]XLSXSheet{{Name: "Sheet1", Table: table}})
}

func ExportXLSXWorkbook(sheets []XLSXSheet) (File, error) {
	if len(sheets) == 0 {
		return File{}, fmt.Errorf("export.ExportXLSXWorkbook: no sheets")
	}

	book := excelize.NewFile()
	defer book.Close()

	for i, sheet := range sheets {
		var err error
		if i == 0 {
			err = book.SetSheetName(book.GetSheetName(0), sheet.Name)
		} else {
			if index, err := book.GetSheetIndex(sheet.Name); err == nil && index >= 0 {
				return File{}, fmt.Errorf("export.ExportXLSXWorkbook.createSheet: duplicate sheet %q", sheet.Name)
			}
			_, err = book.NewSheet(sheet.Name)
		}
		if err != nil {
			return File{}, fmt.Errorf("export.ExportXLSXWorkbook.createSheet %q: %w", sheet.Name, err)
		}
		if err := writeXLSXSheet(book, sheet.Name, sheet.Table); err != nil {
			return File{}, fmt.Errorf("export.ExportXLSXWorkbook.sheet %q: %w", sheet.Name, err)
		}
	}

	buffer, err := book.WriteToBuffer()
	if err != nil {
		return File{}, fmt.Errorf("export.ExportXLSXWorkbook.write: %w", err)
	}

	return File{ContentType: xlsxContentType, Extension: "xlsx", Data: buffer.Bytes()}, nil
}

func writeXLSXSheet(book *excelize.File, sheet string, table Table) error {
	if len(table.Rows) >= XLSXMaxRows {
		return ErrXLSXRowLimit
	}
	if len(table.Headers) > xlsxMaxColumns {
		return fmt.Errorf("too many columns")
	}
	if err := table.Validate(); err != nil {
		return err
	}
	for i, header := range table.Headers {
		if err := setXLSXCell(book, sheet, i+1, 1, header); err != nil {
			return fmt.Errorf("header %d: %w", i+1, err)
		}
	}
	for i, row := range table.Rows {
		for j, cell := range row {
			if err := setXLSXCell(book, sheet, j+1, i+2, cell); err != nil {
				return fmt.Errorf("row %d column %d: %w", i+2, j+1, err)
			}
		}
	}
	return nil
}

func setXLSXCell(
	book *excelize.File,
	sheet string,
	column, row int,
	value any,
) error {
	cell, err := excelize.CoordinatesToCellName(column, row)
	if err != nil {
		return err
	}

	switch v := value.(type) {
	case nil:
		return nil

	case string:
		if utf8.RuneCountInString(v) > xlsxMaxText {
			return fmt.Errorf("text exceeds XLSX cell limit")
		}

		return book.SetCellStr(sheet, cell, v)

	case int:
		return setXLSXInteger(book, sheet, cell, int64(v))

	case int64:
		return setXLSXInteger(book, sheet, cell, v)

	case float64:
		return book.SetCellFloat(sheet, cell, v, -1, 64)

	case bool:
		return book.SetCellBool(sheet, cell, v)

	default:
		return fmt.Errorf("unsupported cell type %T", value)
	}
}

func setXLSXInteger(
	book *excelize.File,
	sheet, cell string,
	value int64,
) error {
	if value > xlsxMaxInteger || value < -xlsxMaxInteger {
		return book.SetCellStr(
			sheet,
			cell,
			strconv.FormatInt(value, 10),
		)
	}

	return book.SetCellValue(sheet, cell, value)
}
