BEGIN;

CREATE FUNCTION report_dish_popularity(
    p_from timestamptz,
    p_to_exclusive timestamptz,
    p_category_id bigint DEFAULT NULL,
    p_status text DEFAULT 'all'
)
RETURNS TABLE (
    dish_id bigint,
    dish_name text,
    category_id bigint,
    category_name text,
    dish_status text,
    views bigint,
    view_share_percent numeric,
    rank_position bigint
)
LANGUAGE plpgsql
STABLE
AS $$
BEGIN
    IF p_from IS NULL OR p_to_exclusive IS NULL OR p_from >= p_to_exclusive THEN
        RAISE EXCEPTION 'Expected from < to_exclusive'
            USING ERRCODE = '22023';
    END IF;

    IF p_category_id IS NOT NULL AND p_category_id <= 0 THEN
        RAISE EXCEPTION 'Expected a positive category ID, got %', p_category_id
            USING ERRCODE = '22023';
    END IF;

    IF p_status IS NULL OR p_status NOT IN (
        'all', 'active', 'stopped', 'archived', 'deleted'
    ) THEN
        RAISE EXCEPTION 'Unknown dish status: %', p_status
            USING ERRCODE = '22023';
    END IF;

    RETURN QUERY
    WITH period_views AS (
        SELECT v.dish_id, count(*) AS view_count
        FROM dish_views AS v
        WHERE v.viewed_at >= p_from
          AND v.viewed_at < p_to_exclusive
        GROUP BY v.dish_id
    ),
    candidates AS (
        SELECT
            coalesce(d.id, v.dish_id) AS id,
            coalesce(d.name, 'Удалённое блюдо #' || v.dish_id::text) AS name,
            d.category_id AS cat_id,
            c.name AS cat_name,
            CASE
                WHEN d.id IS NULL THEN 'deleted'
                WHEN d.is_archived THEN 'archived'
                WHEN d.stopped_until > statement_timestamp() THEN 'stopped'
                ELSE 'active'
            END AS status,
            coalesce(v.view_count, 0::bigint) AS view_count
        FROM dishes AS d
        FULL JOIN period_views AS v ON v.dish_id = d.id
        LEFT JOIN categories AS c ON c.id = d.category_id
    ),
    filtered AS (
        SELECT x.*
        FROM candidates AS x
        WHERE (p_category_id IS NULL OR x.cat_id = p_category_id)
          AND (p_status = 'all' OR x.status = p_status)
    ),
    ranked AS (
        SELECT
            f.*,
            sum(f.view_count) OVER () AS total_views,
            dense_rank() OVER (ORDER BY f.view_count DESC) AS place
        FROM filtered AS f
    )
    SELECT
        r.id,
        r.name,
        r.cat_id,
        r.cat_name,
        r.status,
        r.view_count,
        coalesce(
            round(100.0 * r.view_count / nullif(r.total_views, 0), 2),
            0::numeric
        ),
        r.place
    FROM ranked AS r
    ORDER BY r.place, r.id;
END;
$$;

COMMIT;