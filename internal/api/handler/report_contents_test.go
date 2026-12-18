package handler

import (
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"
	"strings"
	"testing"
)

type reportTestColumn struct {
	key   string
	title string
}

func TestReportContentsIntegration(t *testing.T) {
	router := isolatedReportRouter(t)

	views := []reportTestColumn{
		{"period_start", "Начало периода"},
		{"period_end", "Конец периода"},
		{"views", "Просмотры"},
		{"unique_dishes", "Уникальные блюда"},
		{"views_change", "Изменение просмотров"},
		{"views_change_percent", "Изменение просмотров, %"},
		{"meta.refreshed_at", "Время обновления статистики (UTC)"},
	}
	popularity := []reportTestColumn{
		{"dish_id", "ID блюда"},
		{"dish_name", "Название блюда"},
		{"category_id", "ID категории"},
		{"category_name", "Название категории"},
		{"dish_status", "Статус блюда"},
		{"views", "Просмотры"},
		{"view_share_percent", "Доля просмотров, %"},
		{"rank_position", "Место в рейтинге"},
	}
	byCategory := append(popularity, reportTestColumn{"category_views", "Просмотры категории"})
	menu := []reportTestColumn{
		{"dish_id", "ID блюда"},
		{"dish_name", "Название блюда"},
		{"category_id", "ID категории"},
		{"category_name", "Название категории"},
		{"portion_weight", "Вес порции, г"},
		{"calories", "Калорийность, ккал"},
		{"protein", "Белки, г"},
		{"fat", "Жиры, г"},
		{"carbohydrates", "Углеводы, г"},
		{"is_manual", "КБЖУ заданы вручную"},
		{"dish_status", "Статус блюда"},
		{"allergens", "Аллергены (JSON)"},
	}
	allergens := []reportTestColumn{
		{"allergen_id", "ID аллергена"},
		{"allergen_name", "Название аллергена"},
		{"ingredient_count", "Ингредиенты с аллергеном"},
		{"dish_count", "Блюда с аллергеном"},
		{"menu_dish_count", "Всего блюд в выборке"},
		{"dish_share_percent", "Доля блюд с аллергеном, %"},
	}
	ingredients := []reportTestColumn{
		{"ingredient_id", "ID ингредиента"},
		{"ingredient_name", "Название ингредиента"},
		{"dish_count", "Количество блюд"},
		{"dishes", "Блюда (JSON)"},
	}
	audit := []reportTestColumn{
		{"audit_id", "ID записи аудита"},
		{"changed_at", "Дата изменения (UTC)"},
		{"admin_id", "ID администратора"},
		{"admin_login", "Логин администратора"},
		{"entity_type", "Тип сущности"},
		{"entity_id", "ID сущности"},
		{"operation", "Операция"},
		{"old_data", "Данные до изменения (JSON)"},
		{"new_data", "Данные после изменения (JSON)"},
		{"page", "Страница"},
		{"limit", "Размер страницы"},
	}

	const period = "from=2026-12-07&to=2026-12-09"
	const history = "entity_type=dishes&entity_id=3&admin_id=1"
	cases := []struct {
		name, path string
		columns    []reportTestColumn
		rows       int
	}{
		{"views", "views?" + period + "&dish_id=1", views, 3},
		{"weekly", "views?" + period + "&grain=week", views, 1},
		{"popularity", "popularity?" + period, popularity, 3},
		{"category", "popularity?" + period + "&min_category_views=4", byCategory, 2},
		{"zero_threshold", "popularity?" + period + "&category_id=2&min_category_views=0", byCategory, 1},
		{"empty", "popularity?" + period + "&min_category_views=5", byCategory, 0},
		{"menu", "menu-composition", menu, 3},
		{"manual", "menu-composition?min_calories=250.25&max_calories=250.25", menu, 1},
		{"allergens", "allergens", allergens, 3},
		{"empty_category", "allergens?category_id=3", allergens, 3},
		{"ingredients", "ingredients", ingredients, 3},
		{"unused", "ingredients?only_unused=true", ingredients, 1},
		{"audit", "audit?" + history, audit, 3},
		{"first_page", "audit?" + history + "&page=1&limit=2", audit, 2},
		{"second_page", "audit?" + history + "&page=2&limit=2", audit, 1},
		{"no_admin", "audit?entity_type=ingredients", audit, 3},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			response := requestReport(t, router, tc.path, true, http.StatusOK)
			var body map[string]any
			decoder := json.NewDecoder(response.Body)
			decoder.UseNumber()
			if err := decoder.Decode(&body); err != nil {
				t.Fatal(err)
			}
			key := "items"
			if strings.HasPrefix(tc.path, "views?") {
				key = "periods"
			}
			items, ok := body[key].([]any)
			if !ok || len(items) != tc.rows {
				t.Fatalf("expected %d rows in %s, got %v", tc.rows, key, body[key])
			}

			if tc.name == "weekly" && items[0].(map[string]any)["views"] != json.Number("4") {
				t.Fatalf("weekly total includes deleted dish: %v", items)
			}

			separator := "?"
			if strings.Contains(tc.path, "?") {
				separator = "&"
			}
			for _, format := range []string{"csv", "xlsx", "ods"} {
				t.Run(format, func(t *testing.T) {
					path := tc.path + separator + "format=" + format
					file := requestReport(t, router, path, true, http.StatusOK)
					rows := readReportRows(t, format, file.Body.Bytes())
					if len(rows) != len(items)+1 {
						t.Fatalf("got %d rows including header, want %d", len(rows), len(items)+1)
					}
					for i, row := range rows {
						if len(row) != len(tc.columns) {
							t.Fatalf("row %d: got %d columns, want %d", i+1, len(row), len(tc.columns))
						}
					}
					for j, col := range tc.columns {
						if rows[0][j] != col.title {
							t.Fatalf("column %d: got %q, want %q", j+1, rows[0][j], col.title)
						}
					}
					if tc.name == "unused" && !reflect.DeepEqual(rows[1], []string{"3", "Соль", "0", "[]"}) {
						t.Fatalf("unexpected unused ingredient row: %q", rows[1])
					}
					for i, raw := range items {
						item, ok := raw.(map[string]any)
						if !ok {
							t.Fatalf("invalid JSON row %d", i)
						}
						for j, col := range tc.columns {
							want, exists := item[col.key]
							switch col.key {
							case "meta.refreshed_at":
								meta, _ := body["meta"].(map[string]any)
								want, exists = meta["refreshed_at"]
							case "page", "limit":
								want, exists = body[col.key]
							}
							if !exists {
								t.Fatalf("missing JSON field %s", col.key)
							}
							checkReportCell(t, i+2, col.key, rows[i+1][j], want)
						}
					}
				})
			}
		})
	}
}

func checkReportCell(t *testing.T, row int, key, got string, want any) {
	t.Helper()
	switch key {
	case "allergens", "dishes", "old_data", "new_data":
		var value any
		decoder := json.NewDecoder(strings.NewReader(got))
		decoder.UseNumber()
		if !json.Valid([]byte(got)) || decoder.Decode(&value) != nil || !reflect.DeepEqual(value, want) {
			t.Errorf("row %d, %s: got %q, want %v", row, key, got, want)
		}
	default:
		expected := ""
		if want != nil {
			expected = fmt.Sprint(want)
		}
		if got != expected {
			t.Errorf("row %d, %s: got %q, want %q", row, key, got, expected)
		}
	}
}
