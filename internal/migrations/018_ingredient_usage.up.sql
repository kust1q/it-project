BEGIN;

CREATE FUNCTION report_ingredient_usage(
    p_category_id bigint DEFAULT NULL,
    p_ingredient_id bigint DEFAULT NULL,
    p_only_unused boolean DEFAULT false
)
RETURNS TABLE (
    ingredient_id bigint,
    ingredient_name text,
    dish_count bigint,
    dishes jsonb
)
LANGUAGE plpgsql
STABLE
AS $$
BEGIN
    IF p_category_id <= 0 OR p_ingredient_id <= 0 THEN
        RAISE EXCEPTION 'Category and ingredient IDs must be positive'
            USING ERRCODE = '22023';
    END IF;

    IF p_only_unused IS NULL THEN
        RAISE EXCEPTION 'Expected a boolean value for only_unused'
            USING ERRCODE = '22023';
    END IF;

    IF p_only_unused THEN
        RETURN QUERY
        SELECT
            i.id,
            i.name,
            0::bigint,
            '[]'::jsonb
        FROM ingredients AS i
        WHERE (p_ingredient_id IS NULL OR i.id = p_ingredient_id)
          AND NOT EXISTS (
              SELECT 1
              FROM dish_ingredients AS di
              JOIN dishes AS d ON d.id = di.dish_id
              WHERE di.ingredient_id = i.id
                AND (p_category_id IS NULL OR d.category_id = p_category_id)
          )
        ORDER BY i.name, i.id;

        RETURN;
    END IF;

    RETURN QUERY
    WITH usage_rows AS (
        SELECT
            di.ingredient_id,
            d.id AS dish_id,
            d.name AS dish_name
        FROM dish_ingredients AS di
        JOIN dishes AS d ON d.id = di.dish_id
        WHERE (p_category_id IS NULL OR d.category_id = p_category_id)
          AND (p_ingredient_id IS NULL OR di.ingredient_id = p_ingredient_id)
    )
    SELECT
        i.id,
        i.name,
        count(u.dish_id),
        coalesce(
            jsonb_agg(
                jsonb_build_object('id', u.dish_id, 'name', u.dish_name)
                ORDER BY u.dish_name, u.dish_id
            ) FILTER (WHERE u.dish_id IS NOT NULL),
            '[]'::jsonb
        )
    FROM ingredients AS i
    LEFT JOIN usage_rows AS u ON u.ingredient_id = i.id
    WHERE p_ingredient_id IS NULL OR i.id = p_ingredient_id
    GROUP BY i.id, i.name
    ORDER BY i.name, i.id;
END;
$$;

COMMIT;