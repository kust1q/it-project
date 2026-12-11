BEGIN;

DROP PROCEDURE refresh_daily_dish_views();
DROP TABLE daily_dish_views_refresh;
DROP MATERIALIZED VIEW daily_dish_views;

COMMIT;