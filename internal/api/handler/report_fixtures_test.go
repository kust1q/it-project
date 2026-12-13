package handler

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/csv"
	"encoding/xml"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/jmoiron/sqlx"
	"github.com/xuri/excelize/v2"

	"project/internal/config"
	"project/internal/repository/postgres"
	"project/internal/services/analytics"
)

func isolatedReportRouter(t *testing.T) http.Handler {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	ctx := t.Context()
	control, err := sqlx.ConnectContext(ctx, "postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { control.Close() })

	schema := fmt.Sprintf("reports_test_%d", time.Now().UnixNano())
	if _, err := control.ExecContext(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if _, err := control.ExecContext(cleanup, "DROP SCHEMA "+schema+" CASCADE"); err != nil {
			t.Errorf("drop test schema: %v", err)
		}
	})

	if strings.HasPrefix(dsn, "postgres://") || strings.HasPrefix(dsn, "postgresql://") {
		u, err := url.Parse(dsn)
		if err != nil {
			t.Fatal("invalid test database URL")
		}
		q := u.Query()
		q.Set("search_path", schema)
		u.RawQuery = q.Encode()
		dsn = u.String()
	} else {
		dsn += " search_path=" + schema
	}

	db, err := sqlx.ConnectContext(ctx, "postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	var current string
	if err := db.GetContext(ctx, &current, "SELECT current_schema()"); err != nil || current != schema {
		t.Fatalf("unexpected test schema %q: %v", current, err)
	}
	files, err := filepath.Glob(filepath.Join("..", "..", "migrations", "*.up.sql"))
	if err != nil || len(files) == 0 {
		t.Fatalf("cannot find migrations: %v", err)
	}
	for _, path := range files {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.ExecContext(ctx, string(data)); err != nil {
			t.Fatalf("%s: %v", path, err)
		}
	}
	if _, err := db.ExecContext(ctx, reportFixtureSQL); err != nil {
		t.Fatalf("seed reports: %v", err)
	}
	return New(Dependencies{
		Admin:     catalogTestAdmin{id: 1},
		Analytics: analytics.New(postgres.NewRepository(db)),
	}, config.AdminConfig{}, slog.Default()).InitRouters()
}

const reportFixtureSQL = `
INSERT INTO categories(name) VALUES ('Основное'), ('Архив'), ('Пустая');
INSERT INTO admins(login,password_hash) VALUES ('editor','unused');
INSERT INTO ingredients(name,calories,protein,fat,carbohydrates) VALUES
    ('Молоко',200,10,4,20), ('Соя',100,4,2,10), ('Соль',0,0,0,0);
INSERT INTO allergens(name) VALUES ('Молоко'), ('Соя'), ('Орехи');
INSERT INTO ingredient_allergens(ingredient_id,allergen_id) VALUES (1,1),(2,1),(1,2);

BEGIN;
SET LOCAL app.current_admin_id='1';
INSERT INTO dishes(category_id,name,portion_weight,price,is_archived) VALUES
    (1,'Суп; "Дня"',100,300,false),
    (1,'Каша',100,500,false),
    (1,'Удаляемое блюдо',100,300,false),
    (2,'Архивное блюдо',100,400,true);
INSERT INTO dish_ingredients(dish_id,ingredient_id,weight) VALUES (1,1,50),(1,2,50),(2,1,100);
UPDATE dish_nutrition SET is_manual=true, calories=250.25, protein=0, fat=5.5, carbohydrates=20
WHERE dish_id=2;
INSERT INTO dish_views(dish_id,viewed_at) VALUES
    (1,'2026-12-07 12:00+00'), (1,'2026-12-09 12:00+00'),
    (2,'2026-12-08 12:00+00'), (2,'2026-12-09 12:00+00'),
    (3,'2026-12-08 12:00+00');
UPDATE dishes SET price=310 WHERE id=3;
DELETE FROM dishes WHERE id=3;
COMMIT;
CALL refresh_daily_dish_views();
`

func readReportRows(t *testing.T, format string, data []byte) [][]string {
	t.Helper()
	switch format {
	case "csv":
		bom := []byte{0xef, 0xbb, 0xbf}
		if !bytes.HasPrefix(data, bom) || !utf8.Valid(data) {
			t.Fatal("expected UTF-8 CSV with BOM")
		}
		r := csv.NewReader(bytes.NewReader(data[len(bom):]))
		r.Comma = ';'
		rows, err := r.ReadAll()
		if err != nil {
			t.Fatal(err)
		}
		return rows
	case "xlsx":
		book, err := excelize.OpenReader(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		defer book.Close()
		sheet := book.GetSheetName(0)
		rows, err := book.GetRows(sheet, excelize.Options{RawCellValue: true})
		if err != nil {
			t.Fatal(err)
		}
		for i, row := range rows {
			for j := range row {
				cell, err := excelize.CoordinatesToCellName(j+1, i+1)
				if err != nil {
					t.Fatal(err)
				}
				formula, err := book.GetCellFormula(sheet, cell)
				if err != nil || formula != "" {
					t.Fatalf("unexpected formula in %s: %q, %v", cell, formula, err)
				}
				kind, err := book.GetCellType(sheet, cell)
				if err != nil {
					t.Fatal(err)
				}
				if kind == excelize.CellTypeBool {
					switch row[j] {
					case "1":
						row[j] = "true"
					case "0":
						row[j] = "false"
					default:
						t.Fatalf("unexpected boolean in %s", cell)
					}
				}
			}
		}
		return rows
	case "ods":
		return readReportODS(t, data)
	default:
		t.Fatalf("unsupported report format %q", format)
		return nil
	}
}

func readReportODS(t *testing.T, data []byte) [][]string {
	t.Helper()
	archive, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	file, err := archive.Open("content.xml")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	content, err := io.ReadAll(file)
	if err != nil {
		t.Fatal(err)
	}
	content = bytes.ReplaceAll(content, []byte("<text:s/>"), []byte(" "))
	content = bytes.ReplaceAll(content, []byte("<text:line-break/>"), []byte("\n"))
	content = bytes.ReplaceAll(content, []byte("<text:tab/>"), []byte("\t"))
	var doc struct {
		Rows []struct {
			Cells []struct {
				Text    string  `xml:"p"`
				Number  string  `xml:"value,attr"`
				Boolean string  `xml:"boolean-value,attr"`
				Formula *string `xml:"formula,attr"`
			} `xml:"table-cell"`
		} `xml:"body>spreadsheet>table>table-row"`
	}
	if err := xml.Unmarshal(content, &doc); err != nil {
		t.Fatal(err)
	}
	rows := make([][]string, len(doc.Rows))
	for i, row := range doc.Rows {
		for _, c := range row.Cells {
			if c.Formula != nil {
				t.Fatal("unexpected ODS formula")
			}
			value := c.Text
			if c.Number != "" {
				value = c.Number
			} else if c.Boolean != "" {
				value = c.Boolean
			}
			rows[i] = append(rows[i], value)
		}
	}
	return rows
}

func TestReportExportFixtureIntegration(t *testing.T) {
	router := isolatedReportRouter(t)
	want := [][]string{
		{"ID ингредиента", "Название ингредиента", "Количество блюд", "Блюда (JSON)"},
		{"3", "Соль", "0", "[]"},
	}
	for _, format := range []string{"csv", "xlsx", "ods"} {
		t.Run(format, func(t *testing.T) {
			w := requestReport(t, router, "ingredients?only_unused=true&format="+format, true, http.StatusOK)
			got := readReportRows(t, format, w.Body.Bytes())
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("got %q, want %q", got, want)
			}
		})
	}
}
