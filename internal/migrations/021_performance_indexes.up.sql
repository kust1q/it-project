BEGIN;

CREATE INDEX dish_views_viewed_at_idx
    ON dish_views (viewed_at) INCLUDE (dish_id, id);

CREATE INDEX daily_dish_views_dish_date_idx
    ON daily_dish_views (dish_id, view_date) INCLUDE (view_count);

CREATE INDEX audit_log_entity_history_idx
    ON audit_log (entity_type, entity_id, changed_at DESC, id DESC);

COMMIT;
