BEGIN;

DROP INDEX audit_log_entity_history_idx;
DROP INDEX daily_dish_views_dish_date_idx;
DROP INDEX dish_views_viewed_at_idx;

COMMIT;
