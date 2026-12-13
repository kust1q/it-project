\set ON_ERROR_STOP on
-- PostgreSQL, psql. Only for an isolated benchmark schema after migrations 001..020
-- and seed -mode=benchmark -views=250123 -seed=42 -base-date=2026-12-01.
-- Synthetic audit rows simulate changes without updating catalog data.
BEGIN;
SET LOCAL search_path TO perf_menu_76;
SET LOCAL TIME ZONE 'Europe/Moscow';

DO $$
BEGIN
    IF current_schema() IS DISTINCT FROM 'perf_menu_76' THEN
        RAISE EXCEPTION 'Expected the isolated perf_menu_76 schema';
    END IF;
END $$;

LOCK TABLE audit_log IN SHARE ROW EXCLUSIVE MODE;

DO $$
BEGIN
    IF (SELECT count(*) FROM dishes) <> 120
       OR (SELECT count(*) FROM ingredients) <> 160
       OR (SELECT count(*) FROM dish_views) <> 250123
       OR (SELECT count(*) FROM daily_dish_views_refresh) <> 1
       OR EXISTS (SELECT FROM admins)
       OR EXISTS (SELECT FROM audit_log WHERE operation <> 'INSERT') THEN
        RAISE EXCEPTION 'Expected a fresh benchmark dataset, no admins or previous changes';
    END IF;
    IF EXISTS (
        WITH raw AS (
            SELECT (viewed_at AT TIME ZONE 'Europe/Moscow')::date AS view_date,
                   dish_id, count(*) AS n
            FROM dish_views GROUP BY 1, 2
        )
        SELECT FROM raw r FULL JOIN daily_dish_views d USING (view_date, dish_id)
        WHERE r.n IS DISTINCT FROM d.view_count
           OR r.view_date NOT BETWEEN DATE '2026-09-02' AND DATE '2026-11-30'
    ) THEN
        RAISE EXCEPTION 'Unexpected view dates or stale daily statistics';
    END IF;
END $$;

-- 280 entities x 360 changes. Alternate values so each pair returns to baseline.
WITH entities AS (
    SELECT 'dishes' AS kind, id, to_jsonb(d) AS original,
           to_jsonb(d) || jsonb_build_object('price', price + 10) AS modified
    FROM dishes d
    UNION ALL
    SELECT 'ingredients', id, to_jsonb(i),
           to_jsonb(i) || jsonb_build_object('calories', calories + 1)
    FROM ingredients i
), numbered AS (
    SELECT *, row_number() OVER (ORDER BY kind, id) - 1 AS pos
    FROM entities
)
INSERT INTO audit_log (entity_type, entity_id, operation, changed_at, old_data, new_data)
SELECT kind, id, 'UPDATE',
       TIMESTAMPTZ '2026-09-02 00:00:00+03' + step * interval '6 hours'
           + pos * interval '77 seconds',
       CASE WHEN step % 2 = 0 THEN original ELSE modified END,
       CASE WHEN step % 2 = 0 THEN modified ELSE original END
FROM numbered CROSS JOIN generate_series(0, 359) AS steps(step)
ORDER BY step, pos;

DO $$
BEGIN
    IF (SELECT count(*) FROM audit_log WHERE operation = 'UPDATE') <> 100800 THEN
        RAISE EXCEPTION 'Unexpected number of synthetic changes';
    END IF;
END $$;
COMMIT;

VACUUM (ANALYZE) perf_menu_76.dish_views;
VACUUM (ANALYZE) perf_menu_76.daily_dish_views;
VACUUM (ANALYZE) perf_menu_76.audit_log;
ANALYZE perf_menu_76.dishes;
ANALYZE perf_menu_76.categories;
ANALYZE perf_menu_76.admins;

SELECT (SELECT count(*) FROM perf_menu_76.dish_views) AS views,
       (SELECT count(*) FROM perf_menu_76.daily_dish_views) AS daily_groups,
       count(*) FILTER (WHERE operation = 'INSERT') AS seed_audit,
       count(*) FILTER (WHERE operation = 'UPDATE') AS synthetic_audit,
       count(*) AS audit_total
FROM perf_menu_76.audit_log;
