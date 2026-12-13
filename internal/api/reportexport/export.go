package reportexport

import "fmt"

func Export(format Format, table Table) (File, error) {
	switch format {
	case FormatCSV:
		return ExportCSV(table)

	case FormatXLSX:
		return ExportXLSX(table)

	case FormatODS:
		return ExportODS(table)

	default:
		return File{}, fmt.Errorf(
			"reportexport: unsupported file format %q",
			format,
		)
	}
}
