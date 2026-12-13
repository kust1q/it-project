BEGIN;

CREATE MATERIALIZED VIEW daily_dish_views AS
SELECT
    (viewed_at AT TIME ZONE 'Europe/Moscow')::date AS view_date,
    dish_id,
    COUNT(*) AS view_count
FROM dish_views
GROUP BY (viewed_at AT TIME ZONE 'Europe/Moscow')::date, dish_id
WITH DATA;

CREATE UNIQUE INDEX daily_dish_views_date_dish_idx
    ON daily_dish_views (view_date, dish_id);

CREATE TABLE daily_dish_views_refresh (
    singleton boolean PRIMARY KEY DEFAULT true CHECK (singleton),
    refreshed_at timestamptz NOT NULL
);

INSERT INTO daily_dish_views_refresh (refreshed_at)
VALUES (clock_timestamp());

CREATE PROCEDURE refresh_daily_dish_views()
LANGUAGE plpgsql
AS $$
BEGIN
    REFRESH MATERIALIZED VIEW CONCURRENTLY daily_dish_views;

    INSERT INTO daily_dish_views_refresh (refreshed_at)
    VALUES (clock_timestamp())
    ON CONFLICT (singleton) DO UPDATE
    SET refreshed_at = EXCLUDED.refreshed_at;
END;
$$;

COMMIT;