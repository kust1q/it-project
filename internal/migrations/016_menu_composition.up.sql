BEGIN;

CREATE FUNCTION report_menu_composition(
    p_category_id bigint DEFAULT NULL,
    p_min_calories numeric DEFAULT NULL,
    p_max_calories numeric DEFAULT NULL,
    p_allergen_id bigint DEFAULT NULL,
    p_status text DEFAULT 'all'
)
RETURNS TABLE (
    dish_id bigint,
    dish_name text,
    category_id bigint,
    category_name text,
    portion_weight numeric,
    calories numeric,
    protein numeric,
    fat numeric,
    carbohydrates numeric,
    is_manual boolean,
    dish_status text,
    allergens jsonb
)
LANGUAGE plpgsql
STABLE
AS $$
BEGIN
    IF p_category_id <= 0 OR p_allergen_id <= 0 THEN
        RAISE EXCEPTION 'Category and allergen IDs must be positive'
            USING ERRCODE = '22023';
    END IF;

    IF p_min_calories IN ('NaN'::numeric, 'Infinity'::numeric)
       OR p_max_calories IN ('NaN'::numeric, 'Infinity'::numeric)
       OR p_min_calories < 0
       OR p_max_calories < 0
       OR p_min_calories > p_max_calories THEN
        RAISE EXCEPTION 'Expected finite non-negative calorie bounds with min <= max'
            USING ERRCODE = '22023';
    END IF;

    IF p_status IS NULL OR p_status NOT IN (
        'all', 'active', 'stopped', 'archived'
    ) THEN
        RAISE EXCEPTION 'Unknown menu status: %', p_status
            USING ERRCODE = '22023';
    END IF;

    RETURN QUERY
    WITH menu AS (
        SELECT
            d.id,
            d.name,
            d.category_id AS cat_id,
            c.name AS cat_name,
            d.portion_weight,
            n.calories,
            n.protein,
            n.fat,
            n.carbohydrates,
            coalesce(n.is_manual, false) AS manual_mode,
            CASE
                WHEN d.is_archived THEN 'archived'
                WHEN d.stopped_until > statement_timestamp() THEN 'stopped'
                ELSE 'active'
            END AS status
        FROM dishes AS d
        JOIN categories AS c ON c.id = d.category_id
        JOIN dish_nutrition_view AS n ON n.dish_id = d.id
        WHERE (p_category_id IS NULL OR d.category_id = p_category_id)
          AND (p_min_calories IS NULL OR n.calories >= p_min_calories)
          AND (p_max_calories IS NULL OR n.calories <= p_max_calories)
          AND (
              p_allergen_id IS NULL
              OR EXISTS (
                  SELECT 1
                  FROM dish_allergens_view AS da
                  WHERE da.dish_id = d.id
                    AND da.allergen_id = p_allergen_id
              )
          )
    )
    SELECT
        m.id,
        m.name,
        m.cat_id,
        m.cat_name,
        m.portion_weight,
        m.calories,
        m.protein,
        m.fat,
        m.carbohydrates,
        m.manual_mode,
        m.status,
        coalesce(a.items, '[]'::jsonb)
    FROM menu AS m
    CROSS JOIN LATERAL (
        SELECT jsonb_agg(
            jsonb_build_object('id', al.id, 'name', al.name)
            ORDER BY al.name, al.id
        ) AS items
        FROM dish_allergens_view AS da
        JOIN allergens AS al ON al.id = da.allergen_id
        WHERE da.dish_id = m.id
    ) AS a
    WHERE p_status = 'all' OR m.status = p_status
    ORDER BY m.cat_name, m.name, m.id;
END;
$$;

COMMIT;