\set ON_ERROR_STOP on

BEGIN;
SET LOCAL ROLE restaurant_app;

DO $$
DECLARE
    test_category_id bigint;
    test_dish_id bigint;
    test_ingredient_id bigint;
BEGIN
    IF has_schema_privilege('public', 'CREATE')
       OR has_table_privilege('admins', 'INSERT, UPDATE, DELETE')
       OR has_table_privilege('audit_log', 'UPDATE, DELETE')
       OR has_table_privilege('dish_views', 'UPDATE, DELETE') THEN
        RAISE EXCEPTION 'Application role has privileges beyond its API operations';
    END IF;

    INSERT INTO categories (name) VALUES ('access_check_' || txid_current())
    RETURNING id INTO test_category_id;
    INSERT INTO dishes (category_id, name, portion_weight, price)
    VALUES (test_category_id, 'Access check', 100, 100)
    RETURNING id INTO test_dish_id;
    INSERT INTO ingredients (name, calories, protein, fat, carbohydrates)
    VALUES ('access_check_' || txid_current(), 100, 10, 5, 5)
    RETURNING id INTO test_ingredient_id;
    INSERT INTO dish_ingredients (dish_id, ingredient_id, weight)
    VALUES (test_dish_id, test_ingredient_id, 10);
    INSERT INTO dish_ingredients (dish_id, ingredient_id, weight)
    VALUES (test_dish_id, test_ingredient_id, 20)
    ON CONFLICT (dish_id, ingredient_id) DO UPDATE SET weight = EXCLUDED.weight;
    INSERT INTO dish_views (dish_id) VALUES (test_dish_id);
    UPDATE dishes SET price = 110 WHERE id = test_dish_id;

    IF NOT EXISTS (SELECT 1 FROM dish_nutrition_view n WHERE n.dish_id = test_dish_id AND n.calories = 20)
       OR NOT EXISTS (SELECT 1 FROM audit_log a WHERE a.entity_type = 'dishes'
                      AND a.entity_id = test_dish_id AND a.operation = 'UPDATE') THEN
        RAISE EXCEPTION 'Application role failed to create nutrition settings or audit';
    END IF;
    IF NOT EXISTS (
        SELECT 1 FROM report_dish_popularity(now() - interval '1 minute', now() + interval '1 minute', test_category_id) r
        WHERE r.dish_id = test_dish_id AND r.views = 1
    ) THEN
        RAISE EXCEPTION 'Application role failed to read report for a recorded view';
    END IF;

    RAISE NOTICE 'PASS: limited application role can write catalogue data, audit, views and read reports';
END;
$$;

ROLLBACK;
