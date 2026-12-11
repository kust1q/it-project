\set ON_ERROR_STOP on

BEGIN;

DO $$
DECLARE
    test_category_id bigint;
    test_dish_id bigint;
    failed_rule text;
    test_key text := 'db_rules_' || txid_current()::text;
BEGIN
    INSERT INTO categories (name)
    VALUES (test_key)
    RETURNING id INTO test_category_id;

    INSERT INTO dishes (category_id, name, portion_weight, price)
    VALUES (test_category_id, test_key, 200, 300)
    RETURNING id INTO test_dish_id;

    -- Триггер 1. Настройки КБЖУ создаются вместе с блюдом.
    IF NOT EXISTS (
        SELECT 1 FROM dish_nutrition
        WHERE dish_id = test_dish_id AND is_manual = false
    ) THEN
        RAISE EXCEPTION 'Missing automatic nutrition for dish %', test_dish_id;
    END IF;
    RAISE NOTICE 'PASS: dish creation initialized automatic nutrition';

    -- Триггер 2. Аудит сохраняет цену до и после изменения.
    UPDATE dishes SET price = 310 WHERE id = test_dish_id;

    IF NOT EXISTS (
        SELECT 1 FROM audit_log
        WHERE entity_type = 'dishes'
          AND entity_id = test_dish_id
          AND operation = 'UPDATE'
          AND (old_data->>'price')::numeric = 300
          AND (new_data->>'price')::numeric = 310
    ) THEN
        RAISE EXCEPTION 'Missing price change in audit for dish %', test_dish_id;
    END IF;
    RAISE NOTICE 'PASS: audit recorded the old and new prices';

    -- Правило 1. Акция должна заканчиваться позже своего начала.
    BEGIN
        INSERT INTO promotions (name, discount_percent, starts_at, ends_at)
        VALUES (test_key, 10, now(), now() - interval '1 hour');

        RAISE EXCEPTION 'Accepted a promotion ending before its start';
    EXCEPTION WHEN check_violation THEN
        GET STACKED DIAGNOSTICS failed_rule = CONSTRAINT_NAME;
        IF failed_rule IS DISTINCT FROM 'promotions_check' THEN
            RAISE;
        END IF;
    END;
    RAISE NOTICE 'PASS: invalid promotion period was rejected';

    -- Правило 2. Для ручного КБЖУ нужны все четыре значения.
    BEGIN
        UPDATE dish_nutrition
        SET is_manual = true, calories = 120, protein = 5,
            fat = NULL, carbohydrates = 10
        WHERE dish_id = test_dish_id;

        RAISE EXCEPTION 'Accepted manual nutrition with missing fat';
    EXCEPTION WHEN check_violation THEN
        GET STACKED DIAGNOSTICS failed_rule = CONSTRAINT_NAME;
        IF failed_rule IS DISTINCT FROM 'dish_nutrition_values_check' THEN
            RAISE;
        END IF;
    END;
    RAISE NOTICE 'PASS: incomplete manual nutrition was rejected';

    -- Правило 3. У блюда может быть только одна основная фотография.
    INSERT INTO dish_photos (dish_id, object_key, is_primary)
    VALUES (test_dish_id, test_key || '_first', true);

    BEGIN
        INSERT INTO dish_photos (dish_id, object_key, is_primary)
        VALUES (test_dish_id, test_key || '_second', true);

        RAISE EXCEPTION 'Accepted two primary photos for one dish';
    EXCEPTION WHEN unique_violation THEN
        GET STACKED DIAGNOSTICS failed_rule = CONSTRAINT_NAME;
        IF failed_rule IS DISTINCT FROM 'dish_photos_one_primary' THEN
            RAISE;
        END IF;
    END;
    RAISE NOTICE 'PASS: second primary photo was rejected';
END;
$$;

ROLLBACK;