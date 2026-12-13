BEGIN;

DROP TRIGGER trg_disable_empty_promotion ON promotion_dishes;
DROP FUNCTION fn_disable_empty_promotion();

DROP TRIGGER trg_clear_unavailable_dish_of_day ON dishes;
DROP FUNCTION fn_clear_unavailable_dish_of_day();

COMMIT;
