package reportexport

import (
	"fmt"
	"strconv"
	"unicode/utf8"

	"github.com/xuri/excelize/v2"
)

const (
	xlsxContentType = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
	xlsxMaxRows     = 1048576
	xlsxMaxColumns  = 16384
	xlsxMaxText     = 32767
	xlsxMaxInteger  = 999999999999999
)

func ExportXLSX(table Table) (File, error) {
	if err := table.Validate(); err != nil {
		return File{}, fmt.Errorf("reportexport.ExportXLSX: %w", err)
	}

	if len(table.Rows) >= xlsxMaxRows {
		return File{}, fmt.Errorf(
			"reportexport.ExportXLSX: too many rows",
		)
	}

	if len(table.Headers) > xlsxMaxColumns {
		return File{}, fmt.Errorf(
			"reportexport.ExportXLSX: too many columns",
		)
	}

	book := excelize.NewFile()
	defer book.Close()

	sheet := book.GetSheetName(0)

	for i, header := range table.Headers {
		if err := setXLSXCell(book, sheet, i+1, 1, header); err != nil {
			return File{}, fmt.Errorf(
				"reportexport.ExportXLSX.header %d: %w",
				i+1,
				err,
			)
		}
	}

	for i, row := range table.Rows {
		for j, cell := range row {
			if err := setXLSXCell(
				book,
				sheet,
				j+1,
				i+2,
				cell,
			); err != nil {
				return File{}, fmt.Errorf(
					"reportexport.ExportXLSX.row %d column %d: %w",
					i+1,
					j+1,
					err,
				)
			}
		}
	}

	buffer, err := book.WriteToBuffer()
	if err != nil {
		return File{}, fmt.Errorf(
			"reportexport.ExportXLSX.write: %w",
			err,
		)
	}

	return File{
		ContentType: xlsxContentType,
		Extension:   "xlsx",
		Data:        buffer.Bytes(),
	}, nil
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
