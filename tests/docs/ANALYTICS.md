# Аналитика и отчёты

Отчёты доступны администратору через [Swagger UI](http://localhost:8080/swagger). Контракты, фильтры и форматы описаны в [OpenAPI](../../docs/openapi.yml).

## Обновление дневной статистики

Выполните в тестовой БД под ролью владельца объектов после загрузки новых просмотров.

```sql
CALL refresh_daily_dish_views();
SELECT refreshed_at FROM daily_dish_views_refresh WHERE singleton;
```

Динамика просмотров использует дневные итоги последнего пересчёта. Рейтинг и блюдо дня читают события напрямую из `dish_views`.

## Восемь SQL-запросов

Исходники находятся в [миграциях](../../internal/migrations). В таблице отдельно учтены два варианта отчёта о популярности. Многоэтапные расчёты динамики и рейтинга реализованы в `014` и `015`.

| Миграция и объект | Расчёт и используемые конструкции |
|---|---|
| `012 dish_allergens_view` | Дополнительный `VIEW` к `dish_nutrition_view`. Соединение состава с аллергенами ингредиентов и `DISTINCT` дают уникальные пары блюда и аллергена. |
| `014 report_dish_views_dynamics` | CTE строят календарь через `generate_series`, агрегируют события, заполняют пропуски через `LEFT JOIN` и сравнивают соседние периоды через `LAG`. |
| `015 report_dish_popularity` | CTE группируют события по блюду, `FULL JOIN` сохраняет нулевые и исторические позиции, затем применяются фильтры, оконные `SUM` и `DENSE_RANK`. |
| `016 report_menu_composition` | Соединение с КБЖУ, фильтр через подзапрос `EXISTS` и `LATERAL` для агрегации аллергенов. |
| `017 report_allergen_prevalence` | Раздельные CTE со счётчиками, `CROSS JOIN` с размером меню и `LEFT JOIN` для отсутствующих связей. |
| `018 report_ingredient_usage` | `NOT EXISTS` ищет неиспользуемые ингредиенты. Общий режим использует `LEFT JOIN`, `COUNT` и `jsonb_agg`. |
| `019 report_change_history` | Интервал, фильтры сущностей и `LEFT JOIN` с администраторами. Репозиторий применяет `LIMIT` и `OFFSET` после сортировки. |
| `020 report_category_popularity` | Группировка категорий с `HAVING` и оконный рейтинг `DENSE_RANK` с `PARTITION BY`. |

## Проверки

Запустите из корня проекта. `TEST_DATABASE_URL` должна указывать на тестовую PostgreSQL с применёнными миграциями.

```sh
go test ./internal/api/export ./internal/api/handler
psql -X -v ON_ERROR_STOP=1 -d "$TEST_DATABASE_URL" -f tests/scripts/sql/check_analytics.sql
```
