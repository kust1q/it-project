\set ON_ERROR_STOP on
\pset tuples_only on
\pset format unaligned
-- psql -X -q -f tests/scripts/sql/measure_writes.sql
-- Each trial builds logged copies in its own transaction and rolls back.
-- Only the source SELECTs use perf_menu_76. No DML targets the source.
SET TIME ZONE 'Europe/Moscow';
SET statement_timeout = '120s';

CREATE FUNCTION pg_temp.write_trial(run_no int, indexed boolean)
RETURNS TABLE (trial int, with_indexes boolean, task text, affected bigint,
               elapsed_ms numeric, wal_bytes bigint)
LANGUAGE plpgsql AS $body$
DECLARE
    plan json;
    started timestamptz;
    n bigint;
BEGIN
    trial := run_no;
    with_indexes := indexed;
    CREATE SCHEMA perf_write_scratch;
    SET LOCAL search_path TO perf_write_scratch, pg_catalog;

    CREATE TABLE dish_views (LIKE perf_menu_76.dish_views
        INCLUDING DEFAULTS INCLUDING IDENTITY INCLUDING CONSTRAINTS);
    INSERT INTO dish_views (dish_id, viewed_at)
        SELECT dish_id, viewed_at FROM perf_menu_76.dish_views ORDER BY id;
    GET DIAGNOSTICS n = ROW_COUNT;
    IF n <> 250123 THEN RAISE EXCEPTION 'Unexpected view count %', n; END IF;
    ALTER TABLE dish_views ADD PRIMARY KEY (id);
    ANALYZE dish_views;

    CREATE MATERIALIZED VIEW daily_dish_views AS
        SELECT (viewed_at AT TIME ZONE 'Europe/Moscow')::date AS view_date,
               dish_id, count(*) AS view_count
        FROM dish_views GROUP BY 1, 2;
    CREATE UNIQUE INDEX daily_dish_views_date_dish_idx
        ON daily_dish_views (view_date, dish_id);
    ANALYZE daily_dish_views;

    CREATE TABLE admins (id bigint PRIMARY KEY);
    CREATE TABLE audit_log (LIKE perf_menu_76.audit_log
        INCLUDING DEFAULTS INCLUDING IDENTITY INCLUDING CONSTRAINTS);
    INSERT INTO audit_log (admin_id, entity_type, entity_id, operation, changed_at, old_data, new_data)
        SELECT admin_id, entity_type, entity_id, operation, changed_at, old_data, new_data
        FROM perf_menu_76.audit_log ORDER BY id;
    GET DIAGNOSTICS n = ROW_COUNT;
    IF n <> 102012 THEN RAISE EXCEPTION 'Unexpected audit count %', n; END IF;
    ALTER TABLE audit_log ADD PRIMARY KEY (id);
    ALTER TABLE audit_log ADD FOREIGN KEY (admin_id) REFERENCES admins(id) ON DELETE RESTRICT;
    ANALYZE audit_log;

    IF indexed THEN
        CREATE INDEX dish_views_viewed_at_idx ON dish_views (viewed_at) INCLUDE (dish_id, id);
        CREATE INDEX daily_dish_views_dish_date_idx ON daily_dish_views (dish_id, view_date) INCLUDE (view_count);
        CREATE INDEX audit_log_entity_history_idx ON audit_log (entity_type, entity_id, changed_at DESC, id DESC);
    END IF;

    -- Fixed input for both variants, outside the measured statements.
    CREATE TABLE view_input AS
        SELECT dish_id, TIMESTAMPTZ '2026-12-01 00:00:00+03' + id * interval '1 second' AS viewed_at
        FROM dish_views WHERE id <= 5000 ORDER BY id;
    CREATE TABLE audit_input AS
        SELECT entity_type, entity_id, operation, old_data, new_data,
               TIMESTAMPTZ '2026-12-01 00:00:00+03' + id * interval '1 second' AS changed_at
        FROM audit_log WHERE operation = 'UPDATE' ORDER BY id LIMIT 5000;
    ANALYZE view_input;
    ANALYZE audit_input;

    FOR task IN SELECT unnest(ARRAY['insert_views','update_views','insert_audit']) LOOP
        EXECUTE 'EXPLAIN (ANALYZE, BUFFERS, WAL, TIMING OFF, FORMAT JSON) ' ||
            CASE task
                WHEN 'insert_views' THEN
                    'INSERT INTO dish_views (dish_id,viewed_at) SELECT dish_id,viewed_at FROM view_input'
                WHEN 'update_views' THEN
                    'UPDATE dish_views SET viewed_at = viewed_at + interval ''1 second'' WHERE id BETWEEN 1 AND 5000'
                WHEN 'insert_audit' THEN
                    'INSERT INTO audit_log (entity_type,entity_id,operation,old_data,new_data,changed_at)
                     SELECT entity_type,entity_id,operation,old_data,new_data,changed_at FROM audit_input'
            END INTO plan;
        affected := (plan->0->'Plan'->'Plans'->0->>'Actual Rows')::numeric::bigint;
        IF affected IS DISTINCT FROM 5000 THEN RAISE EXCEPTION 'Unexpected input for %', task; END IF;
        elapsed_ms := (plan->0->>'Execution Time')::numeric;
        wal_bytes := (plan->0->'Plan'->>'WAL Bytes')::bigint;
        RETURN NEXT;
    END LOOP;
    IF (SELECT count(*) FROM dish_views) <> 255123
       OR (SELECT count(*) FROM audit_log) <> 107012 THEN
        RAISE EXCEPTION 'Wrong final row counts';
    END IF;

    task := 'refresh_daily';
    started := clock_timestamp();
    REFRESH MATERIALIZED VIEW CONCURRENTLY daily_dish_views;
    elapsed_ms := round(extract(epoch FROM clock_timestamp()-started)*1000,3);
    wal_bytes := NULL;
    SELECT sum(view_count) INTO n FROM daily_dish_views;
    IF n <> 255123 THEN RAISE EXCEPTION 'Wrong refreshed total %', n; END IF;
    SELECT count(*) INTO affected FROM daily_dish_views WHERE view_date=DATE '2026-12-01';
    RETURN NEXT;
END
$body$;

-- Independent transactions, alternating variant order. Discard rounds 1..5.
SELECT 'BEGIN', format('SELECT * FROM pg_temp.write_trial(%s, %L)', r, flag), 'ROLLBACK'
FROM generate_series(1,10) AS rounds(r)
CROSS JOIN (VALUES (false),(true)) AS variants(flag)
ORDER BY r, (flag = (r % 2 = 1))
\gexec

