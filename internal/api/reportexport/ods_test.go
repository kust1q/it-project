package reportexport

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"io"
	"math"
	"reflect"
	"testing"
)

type odsTestCell struct {
	Kind    string  `xml:"value-type,attr"`
	Number  string  `xml:"value,attr"`
	Boolean string  `xml:"boolean-value,attr"`
	Formula *string `xml:"formula,attr"`
	Text    string  `xml:"p"`
}

func readODS(t *testing.T, table Table) [][]odsTestCell {
	t.Helper()

	file, err := ExportODS(table)
	if err != nil {
		t.Fatal(err)
	}

	const mime = "application/vnd.oasis.opendocument.spreadsheet"

	if file.Extension != "ods" || file.ContentType != mime {
		t.Fatal("invalid ODS metadata")
	}

	z, err := zip.NewReader(
		bytes.NewReader(file.Data),
		int64(len(file.Data)),
	)
	if err != nil {
		t.Fatal(err)
	}

	if len(z.File) == 0 ||
		z.File[0].Name != "mimetype" ||
		z.File[0].Method != zip.Store {
		t.Fatal("invalid ODS mimetype entry")
	}

	read := func(name string) []byte {
		t.Helper()

		r, err := z.Open(name)
		if err != nil {
			t.Fatal(err)
		}
		defer r.Close()

		b, err := io.ReadAll(r)
		if err != nil {
			t.Fatal(err)
		}

		return b
	}

	if string(read("mimetype")) != mime ||
		!bytes.Contains(read("META-INF/manifest.xml"), []byte(mime)) {
		t.Fatal("invalid ODS manifest or MIME type")
	}

	data := read("content.xml")

	data = bytes.ReplaceAll(data, []byte("<text:s/>"), []byte(" "))
	data = bytes.ReplaceAll(data, []byte("<text:line-break/>"), []byte("\n"))
	data = bytes.ReplaceAll(data, []byte("<text:tab/>"), []byte("\t"))

	var doc struct {
		Rows []struct {
			Cells []odsTestCell `xml:"table-cell"`
		} `xml:"body>spreadsheet>table>table-row"`
	}

	if err := xml.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}

	rows := make([][]odsTestCell, len(doc.Rows))

	for i, row := range doc.Rows {
		rows[i] = row.Cells
	}

	return rows
}

func TestExportODS(t *testing.T) {
	table := Table{
		Headers: []string{
			"Блюдо",
			"Цена",
			"Активно",
			"ID",
			"Комментарий",
		},
		Rows: [][]any{
			{"Суп  & <чай>\nБорщ\t!", 350.75, true, int64(math.MaxInt64), nil},
			{"Салат", -50, false, int64(math.MinInt64), "Нет в наличии"},
		},
	}

	got := readODS(t, table)

	str := func(s string) odsTestCell {
		return odsTestCell{
			Kind: "string",
			Text: s,
		}
	}

	want := [][]odsTestCell{
		{
			str("Блюдо"),
			str("Цена"),
			str("Активно"),
			str("ID"),
			str("Комментарий"),
		},
		{
			str("Суп  & <чай>\nБорщ\t!"),
			{Kind: "float", Number: "350.75"},
			{Kind: "boolean", Boolean: "true"},
			str("9223372036854775807"),
			{},
		},
		{
			str("Салат"),
			{Kind: "float", Number: "-50"},
			{Kind: "boolean", Boolean: "false"},
			str("-9223372036854775808"),
			str("Нет в наличии"),
		},
	}

	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v\nwant %+v", got, want)
	}
}

func TestExportODSFormulaInjection(t *testing.T) {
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
		Headers: values,
		Rows:    [][]any{make([]any, len(values))},
	}

	for i, v := range values {
		table.Rows[0][i] = v
	}

	rows := readODS(t, table)

	if len(rows) != 2 {
		t.Fatalf("got %d rows", len(rows))
	}

	for i, row := range rows {
		if len(row) != len(values) {
			t.Fatalf("row %d: unexpected width", i)
		}

		for j, c := range row {
			if c.Formula != nil ||
				c.Kind != "string" ||
				c.Text != values[j] {
				t.Errorf("cell [%d,%d]: %+v", i, j, c)
			}
		}
	}
}

func TestExportODSEmptyReport(t *testing.T) {
	got := readODS(t, Table{
		Headers: []string{"Блюдо"},
	})

	if len(got) != 1 ||
		len(got[0]) != 1 ||
		got[0][0].Text != "Блюдо" {
		t.Fatalf("unexpected rows: %+v", got)
	}
}

func TestExportODSInvalidTable(t *testing.T) {
	h := []string{"A"}

	for name, table := range map[string]Table{
		"no headers": {},
		"invalid width": {
			Headers: h,
			Rows:    [][]any{{1, 2}},
		},
		"unsupported type": {
			Headers: h,
			Rows:    [][]any{{[]int{1}}},
		},
		"NaN": {
			Headers: h,
			Rows:    [][]any{{math.NaN()}},
		},
		"infinity": {
			Headers: h,
			Rows:    [][]any{{math.Inf(1)}},
		},
	} {
		t.Run(name, func(t *testing.T) {
			file, err := ExportODS(table)

			if err == nil || len(file.Data) != 0 {
				t.Fatal("expected error and no file")
			}
		})
	}
}
