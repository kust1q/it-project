package reportexport

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"strconv"
	"strings"
	"unicode"
)

func ExportCSV(table Table) (File, error) {
	if err := table.Validate(); err != nil {
		return File{}, fmt.Errorf("reportexport.ExportCSV: %w", err)
	}

	var buffer bytes.Buffer

	buffer.Write([]byte{0xEF, 0xBB, 0xBF})

	writer := csv.NewWriter(&buffer)
	writer.Comma = ';'

	headers := make([]string, len(table.Headers))
	for i, header := range table.Headers {
		headers[i] = safeCSVText(header)
	}

	if err := writer.Write(headers); err != nil {
		return File{}, fmt.Errorf(
			"reportexport.ExportCSV.headers: %w",
			err,
		)
	}

	record := make([]string, len(table.Headers))

	for i, row := range table.Rows {
		for j, cell := range row {
			value, err := csvCellValue(cell)
			if err != nil {
				return File{}, fmt.Errorf(
					"reportexport.ExportCSV.row %d column %d: %w",
					i+1,
					j+1,
					err,
				)
			}

			record[j] = value
		}

		if err := writer.Write(record); err != nil {
			return File{}, fmt.Errorf(
				"reportexport.ExportCSV.row %d: %w",
				i+1,
				err,
			)
		}
	}

	writer.Flush()

	if err := writer.Error(); err != nil {
		return File{}, fmt.Errorf(
			"reportexport.ExportCSV.flush: %w",
			err,
		)
	}

	return File{
		ContentType: "text/csv; charset=utf-8",
		Extension:   "csv",
		Data:        buffer.Bytes(),
	}, nil
}

func csvCellValue(cell any) (string, error) {
	switch value := cell.(type) {
	case nil:
		return "", nil

	case string:
		return safeCSVText(value), nil

	case int:
		return strconv.Itoa(value), nil

	case int64:
		return strconv.FormatInt(value, 10), nil

	case float64:
		return strconv.FormatFloat(value, 'f', -1, 64), nil

	case bool:
		return strconv.FormatBool(value), nil

	default:
		return "", fmt.Errorf("unsupported cell type %T", cell)
	}
}

func safeCSVText(value string) string {
	if value == "" {
		return ""
	}

	switch value[0] {
	case '\t', '\r', '\n':
		return "'" + value
	}

	trimmed := strings.TrimLeftFunc(value, func(r rune) bool {
		return unicode.IsSpace(r) ||
			unicode.IsControl(r) ||
			unicode.Is(unicode.Cf, r)
	})

	for _, r := range trimmed {
		switch r {
		case '=', '+', '-', '@', '＝', '＋', '－', '＠':
			return "'" + value
		}

		break
	}

	return value
}
