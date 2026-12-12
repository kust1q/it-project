package reportexport

import (
	"bytes"
	"errors"
	"fmt"
	"strconv"

	simpleexcel "github.com/spatie/simple-excel-go"
)

const (
	odsContentType = "application/vnd.oasis.opendocument.spreadsheet"
	odsMaxInteger  = 999999999999999
)

func ExportODS(table Table) (File, error) {
	if err := table.Validate(); err != nil {
		return File{}, fmt.Errorf("reportexport.ExportODS: %w", err)
	}

	var buffer bytes.Buffer

	writer, err := simpleexcel.NewStreamWriter("report.ods", &buffer)
	if err != nil {
		return File{}, fmt.Errorf(
			"reportexport.ExportODS.create: %w",
			err,
		)
	}

	writeErr := writeODSRows(writer, table)
	closeErr := writer.Close()

	if err := errors.Join(writeErr, closeErr); err != nil {
		return File{}, fmt.Errorf(
			"reportexport.ExportODS.write: %w",
			err,
		)
	}

	return File{
		ContentType: odsContentType,
		Extension:   "ods",
		Data:        buffer.Bytes(),
	}, nil
}

func writeODSRows(writer *simpleexcel.Writer, table Table) error {
	if err := writer.AddHeader(table.Headers...); err != nil {
		return fmt.Errorf("write headers: %w", err)
	}

	for i, row := range table.Rows {
		values := make([]any, len(row))

		for j, cell := range row {
			values[j] = odsCellValue(cell)
		}

		if err := writer.AddRow(simpleexcel.Row{
			Values: values,
		}); err != nil {
			return fmt.Errorf("write row %d: %w", i+1, err)
		}
	}

	return nil
}

func odsCellValue(value any) any {
	switch v := value.(type) {
	case int:
		return odsInteger(int64(v))

	case int64:
		return odsInteger(v)

	default:
		return value
	}
}

func odsInteger(value int64) any {
	if value > odsMaxInteger || value < -odsMaxInteger {
		return strconv.FormatInt(value, 10)
	}

	return value
}
