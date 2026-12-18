BEGIN;

CREATE FUNCTION report_dish_views_dynamics(
    p_from date,
    p_to date,
    p_grain text DEFAULT 'day',
    p_dish_id bigint DEFAULT NULL
)
RETURNS TABLE (
    period_start date,
    period_end date,
    views bigint,
    unique_dishes bigint,
    views_change bigint,
    views_change_percent numeric
)
LANGUAGE plpgsql
STABLE
AS $$
BEGIN
    IF p_from IS NULL OR p_to IS NULL OR p_from > p_to THEN
        RAISE EXCEPTION 'Expected a non-empty date range with from <= to'
            USING ERRCODE = '22023';
    END IF;

    IF p_grain IS NULL OR p_grain NOT IN ('day', 'week') THEN
        RAISE EXCEPTION 'Expected day or week, got %', p_grain
            USING ERRCODE = '22023';
    END IF;

    IF p_dish_id IS NOT NULL AND p_dish_id <= 0 THEN
        RAISE EXCEPTION 'Expected a positive dish ID, got %', p_dish_id
            USING ERRCODE = '22023';
    END IF;

    RETURN QUERY
    WITH settings AS (
        SELECT CASE WHEN p_grain = 'week' THEN 7 ELSE 1 END AS step_days,
               date_trunc(p_grain, p_from::timestamp)::date AS first_start
    ),
    periods AS (
        SELECT s.first_start + g.day_offset AS bucket_start,
               s.step_days
        FROM settings AS s
        CROSS JOIN LATERAL generate_series(
            0, p_to - s.first_start, s.step_days
        ) AS g(day_offset)
    ),
    totals AS (
        SELECT date_trunc(p_grain, d.view_date::timestamp)::date AS bucket_start,
               sum(d.view_count)::bigint AS view_total,
               count(DISTINCT d.dish_id) AS dish_total
        FROM daily_dish_views AS d
        JOIN dishes AS dish ON dish.id = d.dish_id
        WHERE d.view_date BETWEEN p_from AND p_to
          AND (p_dish_id IS NULL OR d.dish_id = p_dish_id)
        GROUP BY 1
    ),
    filled AS (
        SELECT greatest(p.bucket_start, p_from) AS start_date,
               least(p.bucket_start + (p.step_days - 1), p_to) AS end_date,
               coalesce(t.view_total, 0::bigint) AS view_total,
               coalesce(t.dish_total, 0::bigint) AS dish_total
        FROM periods AS p
        LEFT JOIN totals AS t USING (bucket_start)
    ),
    compared AS (
        SELECT f.*,
               lag(f.view_total) OVER (ORDER BY f.start_date) AS previous_total
        FROM filled AS f
    )
    SELECT c.start_date,
           c.end_date,
           c.view_total,
           c.dish_total,
           c.view_total - c.previous_total,
           round(
               100.0 * (c.view_total - c.previous_total)
               / nullif(c.previous_total, 0),
               2
           )
    FROM compared AS c
    ORDER BY c.start_date;
END;
$$;

COMMIT;
