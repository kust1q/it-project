\set ON_ERROR_STOP on
\pset format unaligned
\pset tuples_only on
-- Run via psql -X -q -f tests/scripts/sql/measure_performance.sql
-- Optional -v nested=1 requires permission to load auto_explain.
BEGIN TRANSACTION ISOLATION LEVEL REPEATABLE READ READ ONLY;
SET LOCAL search_path TO perf_menu_76;
SET LOCAL TIME ZONE 'Europe/Moscow';
SET LOCAL statement_timeout = '60s';

DO $$
BEGIN
    IF current_schema() IS DISTINCT FROM 'perf_menu_76'
       OR (SELECT count(*) FROM dish_views) <> 250123
       OR (SELECT count(*) FROM audit_log) <> 102012
       OR (SELECT sum(view_count) FROM daily_dish_views) IS DISTINCT FROM 250123 THEN
        RAISE EXCEPTION 'Expected prepared perf_menu_76 dataset';
    END IF;
END $$;

SELECT json_build_object(
    'version', current_setting('server_version'),
    'shared_buffers', current_setting('shared_buffers'),
    'work_mem', current_setting('work_mem'),
    'jit', current_setting('jit'),
    'max_parallel_workers_per_gather', current_setting('max_parallel_workers_per_gather'),
    'indexes', (SELECT json_agg(indexname ORDER BY indexname) FROM pg_indexes
                WHERE schemaname = current_schema()
                  AND tablename IN ('dish_views','daily_dish_views','audit_log'))
);

-- Q1: ListDishViewStats, 00:00 through 20:00 inclusive.
SELECT $sql$
SELECT dish_id, count(*) AS view_count, min(viewed_at) AS first_view,
       max(viewed_at) AS last_view, max(id) AS last_id
FROM dish_views
WHERE viewed_at >= TIMESTAMPTZ '2026-11-30 00:00:00+03'
  AND viewed_at <= TIMESTAMPTZ '2026-11-30 20:00:00+03'
GROUP BY dish_id
$sql$ AS q1,
-- Q2: seven days, all categories and statuses.
$sql$
SELECT dish_id, dish_name, category_id, category_name, dish_status, views,
       view_share_percent, rank_position, NULL::bigint AS category_views
FROM report_dish_popularity(
    TIMESTAMPTZ '2026-11-24 00:00:00+03', TIMESTAMPTZ '2026-12-01 00:00:00+03',
    NULL::bigint, 'all'::text)
ORDER BY rank_position, dish_id
$sql$ AS q2,
-- Q3: daily dynamics for dish 1, both endpoint dates included.
$sql$
SELECT d.period_start, d.period_end, d.views, d.unique_dishes,
       d.views_change, d.views_change_percent, m.refreshed_at
FROM report_dish_views_dynamics(
    DATE '2026-09-02', DATE '2026-11-30', 'day'::text, 1::bigint) AS d
CROSS JOIN daily_dish_views_refresh AS m
WHERE m.singleton
ORDER BY d.period_start
$sql$ AS q3,
-- Q4: first page, 20 rows out of 120 matches.
$sql$
SELECT audit_id, changed_at, admin_id, admin_login, entity_type,
       entity_id, operation, old_data, new_data
FROM report_change_history(
    TIMESTAMPTZ '2026-11-01 00:00:00+03', TIMESTAMPTZ '2026-12-01 00:00:00+03',
    NULL::bigint, 'dishes'::text, 1::bigint, 'UPDATE'::text)
ORDER BY changed_at DESC, audit_id DESC
LIMIT 20 OFFSET 0
$sql$ AS q4
\gset

-- Ten rounds in the same session, Q1..Q4 in order.
-- Discard rounds 1..5. Use the median Execution Time from rounds 6..10.
SELECT 'EXPLAIN (ANALYZE, BUFFERS, FORMAT JSON) ' || statement
FROM generate_series(1,10) AS runs(round_no)
CROSS JOIN (VALUES (1, :'q1'), (2, :'q2'), (3, :'q3'), (4, :'q4')) AS q(n,statement)
ORDER BY round_no, n
\gexec

\if :{?nested}
-- Run diagnostics only after all timed rounds. Plans go to stderr.
LOAD 'auto_explain';
SET LOCAL client_min_messages = notice;
SET LOCAL auto_explain.log_level = notice;
SET LOCAL auto_explain.log_nested_statements = on;
SET LOCAL auto_explain.log_analyze = on;
SET LOCAL auto_explain.log_buffers = on;
SET LOCAL auto_explain.log_timing = off;
SET LOCAL auto_explain.log_min_duration = 0;
SELECT count(*) FROM (:q2) AS q2;
SELECT count(*) FROM (:q3) AS q3;
SELECT count(*) FROM (:q4) AS q4;
\endif
COMMIT;
