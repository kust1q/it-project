package reportexport

import "strings"

type Format string

const (
	FormatJSON Format = "json"
	FormatCSV  Format = "csv"
	FormatXLSX Format = "xlsx"
	FormatODS  Format = "ods"
)

func ParseFormat(raw string) (Format, bool) {
	format := Format(strings.ToLower(strings.TrimSpace(raw)))

	switch format {
	case FormatJSON, FormatCSV, FormatXLSX, FormatODS:
		return format, true
	default:
		return "", false
	}
}
