BEGIN;

CREATE FUNCTION report_change_history(
    p_from timestamptz,
    p_to_exclusive timestamptz,
    p_admin_id bigint DEFAULT NULL,
    p_entity_type text DEFAULT NULL,
    p_entity_id bigint DEFAULT NULL,
    p_operation text DEFAULT NULL
)
RETURNS TABLE (
    audit_id bigint,
    changed_at timestamptz,
    admin_id bigint,
    admin_login text,
    entity_type text,
    entity_id bigint,
    operation text,
    old_data jsonb,
    new_data jsonb
)
LANGUAGE plpgsql
STABLE
AS $$
BEGIN
    IF p_from IS NULL OR p_to_exclusive IS NULL OR p_from >= p_to_exclusive THEN
        RAISE EXCEPTION 'Expected from < to_exclusive'
            USING ERRCODE = '22023';
    END IF;

    IF p_admin_id <= 0 OR p_entity_id <= 0 THEN
        RAISE EXCEPTION 'Admin and entity IDs must be positive'
            USING ERRCODE = '22023';
    END IF;

    IF p_entity_type IS NOT NULL AND btrim(p_entity_type) = '' THEN
        RAISE EXCEPTION 'Entity type must not be blank'
            USING ERRCODE = '22023';
    END IF;

    IF p_operation IS NOT NULL
       AND p_operation NOT IN ('INSERT', 'UPDATE', 'DELETE') THEN
        RAISE EXCEPTION 'Unknown audit operation: %', p_operation
            USING ERRCODE = '22023';
    END IF;

    RETURN QUERY
    SELECT
        l.id,
        l.changed_at,
        l.admin_id,
        a.login,
        l.entity_type,
        l.entity_id,
        l.operation,
        l.old_data,
        l.new_data
    FROM audit_log AS l
    LEFT JOIN admins AS a ON a.id = l.admin_id
    WHERE l.changed_at >= p_from
      AND l.changed_at < p_to_exclusive
      AND (p_admin_id IS NULL OR l.admin_id = p_admin_id)
      AND (p_entity_type IS NULL OR l.entity_type = p_entity_type)
      AND (p_entity_id IS NULL OR l.entity_id = p_entity_id)
      AND (p_operation IS NULL OR l.operation = p_operation)
    ORDER BY l.changed_at DESC, l.id DESC;
END;
$$;

COMMIT;