package export

import (
	"fmt"
	"math"
)

func (t Table) Validate() error {
	if len(t.Headers) == 0 {
		return fmt.Errorf("export: missing headers")
	}

	for i, header := range t.Headers {
		if header == "" {
			return fmt.Errorf(
				"export: empty header at column %d",
				i+1,
			)
		}
	}

	for i, row := range t.Rows {
		if len(row) != len(t.Headers) {
			return fmt.Errorf(
				"export: row %d contains %d cells, expected %d",
				i+1,
				len(row),
				len(t.Headers),
			)
		}

		for j, cell := range row {
			switch value := cell.(type) {
			case nil, string, int, int64, bool:
				continue

			case float64:
				if math.IsNaN(value) || math.IsInf(value, 0) {
					return fmt.Errorf(
						"export: invalid number at row %d, column %d",
						i+1,
						j+1,
					)
				}

			default:
				return fmt.Errorf(
					"export: unsupported cell type %T at row %d, column %d",
					cell,
					i+1,
					j+1,
				)
			}
		}
	}

	return nil
}
