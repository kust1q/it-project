BEGIN;

CREATE FUNCTION report_category_popularity(
    p_from timestamptz,
    p_to_exclusive timestamptz,
    p_min_category_views bigint,
    p_category_id bigint DEFAULT NULL,
    p_status text DEFAULT 'all'
)
RETURNS TABLE (
    category_id bigint,
    category_name text,
    category_views numeric,
    dish_id bigint,
    dish_name text,
    dish_status text,
    views bigint,
    category_share_percent numeric,
    rank_in_category bigint
)
LANGUAGE plpgsql
STABLE
AS $$
BEGIN
    IF p_min_category_views IS NULL OR p_min_category_views < 0 THEN
        RAISE EXCEPTION 'Expected a non-negative minimum category view count'
            USING ERRCODE = '22023';
    END IF;

    RETURN QUERY
    WITH dish_stats AS (
        SELECT
            r.category_id,
            r.category_name,
            r.dish_id,
            r.dish_name,
            r.dish_status,
            r.views
        FROM report_dish_popularity(
            p_from, p_to_exclusive, p_category_id, p_status
        ) AS r
        WHERE r.category_id IS NOT NULL
    ),
    eligible_categories AS (
        SELECT
            s.category_id,
            sum(s.views) AS total_views
        FROM dish_stats AS s
        GROUP BY s.category_id
        HAVING sum(s.views) >= p_min_category_views
    )
    SELECT
        s.category_id,
        s.category_name,
        c.total_views,
        s.dish_id,
        s.dish_name,
        s.dish_status,
        s.views,
        coalesce(
            round(100.0 * s.views / nullif(c.total_views, 0), 2),
            0::numeric
        ),
        dense_rank() OVER (
            PARTITION BY s.category_id
            ORDER BY s.views DESC
        )
    FROM dish_stats AS s
    JOIN eligible_categories AS c ON c.category_id = s.category_id
    ORDER BY s.category_name, s.category_id, s.views DESC, s.dish_id;
END;
$$;

COMMIT;