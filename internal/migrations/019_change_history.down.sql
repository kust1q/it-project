BEGIN;

DROP FUNCTION report_change_history(
    timestamptz, timestamptz, bigint, text, bigint, text
);

COMMIT;