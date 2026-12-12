\set ON_ERROR_STOP on

BEGIN;

DO $$
DECLARE
    test_key text := 'analytics_' || txid_current()::text;
    cat_id bigint;
    first_dish bigint;
    second_dish bigint;
    zero_dish bigint;
    ingredient_a bigint;
    ingredient_b bigint;
    shared_allergen bigint;

    actual jsonb;
    expected jsonb;
BEGIN
    INSERT INTO categories (name)
    VALUES (test_key)
    RETURNING id INTO cat_id;

    INSERT INTO dishes (category_id, name, portion_weight, price)
    VALUES (cat_id, test_key || '_first', 100, 300)
    RETURNING id INTO first_dish;

    INSERT INTO dishes (category_id, name, portion_weight, price)
    VALUES (cat_id, test_key || '_second', 100, 200)
    RETURNING id INTO second_dish;

    INSERT INTO dishes (category_id, name, portion_weight, price)
    VALUES (cat_id, test_key || '_zero', 100, 100)
    RETURNING id INTO zero_dish;

    INSERT INTO ingredients (name, calories, protein, fat, carbohydrates)
    VALUES (test_key || '_a', 200, 10, 4, 20)
    RETURNING id INTO ingredient_a;

    INSERT INTO ingredients (name, calories, protein, fat, carbohydrates)
    VALUES (test_key || '_b', 100, 4, 2, 10)
    RETURNING id INTO ingredient_b;

    INSERT INTO allergens (name)
    VALUES (test_key)
    RETURNING id INTO shared_allergen;

    INSERT INTO ingredient_allergens (ingredient_id, allergen_id)
    VALUES (ingredient_a, shared_allergen), (ingredient_b, shared_allergen);

    INSERT INTO dish_ingredients (dish_id, ingredient_id, weight)
    VALUES (first_dish, ingredient_a, 50), (first_dish, ingredient_b, 50);

    -- Понедельник и среда по Москве. Во вторник просмотров нет.
    INSERT INTO dish_views (dish_id, viewed_at)
    VALUES
        (first_dish,  '2026-12-07 00:00:00+03'),
        (first_dish,  '2026-12-09 12:00:00+03'),
        (second_dish, '2026-12-07 12:00:00+03'),
        (second_dish, '2026-12-09 12:00:00+03'),
        (zero_dish,   '2026-12-10 00:00:00+03');

    -- 1. Популярность: ничья, ноль просмотров и исключённая правая граница.
    SELECT jsonb_agg(
        jsonb_build_array(r.dish_id, r.views, r.view_share_percent, r.rank_position)
        ORDER BY r.rank_position, r.dish_id
    )
    INTO actual
    FROM report_dish_popularity(
        '2026-12-07 00:00:00+03', '2026-12-10 00:00:00+03', cat_id
    ) AS r;

    expected := jsonb_build_array(
        jsonb_build_array(first_dish,  2, 50, 1),
        jsonb_build_array(second_dish, 2, 50, 1),
        jsonb_build_array(zero_dish,   0,  0, 2)
    );
    IF actual IS DISTINCT FROM expected THEN
        RAISE EXCEPTION 'Popularity: expected %, got %', expected, actual;
    END IF;
    RAISE NOTICE 'PASS: popularity, tied ranks and period boundary';

    -- 2. Динамика: используем тот же пересчёт, что и для реального отчёта.
    CALL refresh_daily_dish_views();

    SELECT jsonb_agg(
        jsonb_build_array(
            r.period_start, r.views, r.unique_dishes,
            r.views_change, r.views_change_percent
        )
        ORDER BY r.period_start
    )
    INTO actual
    FROM report_dish_views_dynamics(
        '2026-12-07', '2026-12-09', 'day', first_dish
    ) AS r;

    expected := '[
        ["2026-12-07", 1, 1, null, null],
        ["2026-12-08", 0, 0, -1, -100],
        ["2026-12-09", 1, 1, 1, null]
    ]'::jsonb;
    IF actual IS DISTINCT FROM expected THEN
        RAISE EXCEPTION 'Daily dynamics: expected %, got %', expected, actual;
    END IF;

    SELECT jsonb_agg(jsonb_build_array(
        r.period_start, r.period_end, r.views, r.unique_dishes
    ))
    INTO actual
    FROM report_dish_views_dynamics(
        '2026-12-07', '2026-12-09', 'week', first_dish
    ) AS r;

    expected := '[["2026-12-07", "2026-12-09", 2, 1]]'::jsonb;
    IF actual IS DISTINCT FROM expected THEN
        RAISE EXCEPTION 'Weekly dynamics: expected %, got %', expected, actual;
    END IF;
    RAISE NOTICE 'PASS: empty day, daily change and weekly unique dishes';

    -- 3. Состав меню: 50 г каждого ингредиента, один общий аллерген.
    SELECT jsonb_agg(jsonb_build_array(
        r.dish_id, r.portion_weight, r.calories, r.protein,
        r.fat, r.carbohydrates, r.is_manual, r.allergens
    ))
    INTO actual
    FROM report_menu_composition(
        cat_id, 150, 150, shared_allergen, 'active'
    ) AS r;

    expected := jsonb_build_array(jsonb_build_array(
        first_dish, 100, 150, 7, 3, 15, false,
        jsonb_build_array(jsonb_build_object('id', shared_allergen, 'name', test_key))
    ));
    IF actual IS DISTINCT FROM expected THEN
        RAISE EXCEPTION 'Menu composition: expected %, got %', expected, actual;
    END IF;
    RAISE NOTICE 'PASS: portion nutrition, exact calorie bounds and unique allergen';
END;
$$;

ROLLBACK;