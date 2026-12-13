BEGIN;

CREATE FUNCTION report_allergen_prevalence(
    p_category_id bigint DEFAULT NULL,
    p_status text DEFAULT 'all',
    p_allergen_id bigint DEFAULT NULL
)
RETURNS TABLE (
    allergen_id bigint,
    allergen_name text,
    ingredient_count bigint,
    dish_count bigint,
    menu_dish_count bigint,
    dish_share_percent numeric
)
LANGUAGE plpgsql
STABLE
AS $$
BEGIN
    IF p_category_id <= 0 OR p_allergen_id <= 0 THEN
        RAISE EXCEPTION 'Category and allergen IDs must be positive'
            USING ERRCODE = '22023';
    END IF;

    IF p_status IS NULL OR p_status NOT IN (
        'all', 'active', 'stopped', 'archived'
    ) THEN
        RAISE EXCEPTION 'Unknown menu status: %', p_status
            USING ERRCODE = '22023';
    END IF;

    RETURN QUERY
    WITH selected_dishes AS (
        SELECT d.id
        FROM dishes AS d
        WHERE (p_category_id IS NULL OR d.category_id = p_category_id)
          AND (
              p_status = 'all'
              OR p_status = CASE
                  WHEN d.is_archived THEN 'archived'
                  WHEN d.stopped_until > statement_timestamp() THEN 'stopped'
                  ELSE 'active'
              END
          )
    ),
    menu_total AS (
        SELECT count(*) AS total
        FROM selected_dishes
    ),
    ingredient_counts AS (
        SELECT ia.allergen_id, count(*) AS total
        FROM ingredient_allergens AS ia
        WHERE p_allergen_id IS NULL OR ia.allergen_id = p_allergen_id
        GROUP BY ia.allergen_id
    ),
    dish_counts AS (
        SELECT da.allergen_id, count(*) AS total
        FROM selected_dishes AS sd
        JOIN dish_allergens_view AS da ON da.dish_id = sd.id
        WHERE p_allergen_id IS NULL OR da.allergen_id = p_allergen_id
        GROUP BY da.allergen_id
    )
    SELECT
        a.id,
        a.name,
        coalesce(ic.total, 0::bigint),
        coalesce(dc.total, 0::bigint),
        mt.total,
        coalesce(
            round(100.0 * coalesce(dc.total, 0) / nullif(mt.total, 0), 2),
            0::numeric
        )
    FROM allergens AS a
    CROSS JOIN menu_total AS mt
    LEFT JOIN ingredient_counts AS ic ON ic.allergen_id = a.id
    LEFT JOIN dish_counts AS dc ON dc.allergen_id = a.id
    WHERE p_allergen_id IS NULL OR a.id = p_allergen_id
    ORDER BY a.name, a.id;
END;
$$;

COMMIT;