package export

import "strings"

func ParseFormat(raw string) (Format, bool) {
	format := Format(strings.ToLower(strings.TrimSpace(raw)))

	switch format {
	case FormatJSON, FormatCSV, FormatXLSX, FormatODS:
		return format, true
	default:
		return "", false
	}
}
