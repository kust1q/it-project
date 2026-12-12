BEGIN;

DROP FUNCTION report_category_popularity(
    timestamptz, timestamptz, bigint, bigint, text
);

COMMIT;