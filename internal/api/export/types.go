package export

type File struct {
	ContentType string
	Extension   string
	Data        []byte
}

type Table struct {
	Headers []string
	Rows    [][]any
}

type XLSXSheet struct {
	Name  string
	Table Table
}

type Format string

const (
	FormatJSON Format = "json"
	FormatCSV  Format = "csv"
	FormatXLSX Format = "xlsx"
	FormatODS  Format = "ods"
)
