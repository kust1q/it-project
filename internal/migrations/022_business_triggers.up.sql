BEGIN;

CREATE FUNCTION fn_clear_unavailable_dish_of_day()
RETURNS trigger
LANGUAGE plpgsql
AS $$
BEGIN
    DELETE FROM dish_of_day WHERE dish_id = NEW.id;
    RETURN NULL;
END;
$$;

CREATE TRIGGER trg_clear_unavailable_dish_of_day
AFTER UPDATE OF is_archived, stopped_until ON dishes
FOR EACH ROW
WHEN (
    (OLD.is_archived IS DISTINCT FROM NEW.is_archived
        OR OLD.stopped_until IS DISTINCT FROM NEW.stopped_until)
    AND (NEW.is_archived OR NEW.stopped_until > statement_timestamp())
)
EXECUTE FUNCTION fn_clear_unavailable_dish_of_day();

CREATE FUNCTION fn_disable_empty_promotion()
RETURNS trigger
LANGUAGE plpgsql
AS $$
BEGIN
    -- Serialize removals for the same promotion before checking its final links.
    PERFORM 1
    FROM promotions
    WHERE id = OLD.promotion_id AND is_enabled AND NOT applies_to_all
    FOR UPDATE;

    IF FOUND THEN
        UPDATE promotions AS p
        SET is_enabled = false
        WHERE p.id = OLD.promotion_id
          AND NOT EXISTS (
              SELECT 1 FROM promotion_dishes AS pd WHERE pd.promotion_id = p.id
          );
    END IF;
    RETURN NULL;
END;
$$;

-- SavePromotion may remove all old links before inserting replacements.
CREATE CONSTRAINT TRIGGER trg_disable_empty_promotion
AFTER DELETE OR UPDATE OF promotion_id ON promotion_dishes
DEFERRABLE INITIALLY DEFERRED
FOR EACH ROW
EXECUTE FUNCTION fn_disable_empty_promotion();

COMMIT;
