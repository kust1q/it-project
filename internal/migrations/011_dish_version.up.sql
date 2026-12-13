BEGIN;

ALTER TABLE dishes
    ADD COLUMN version bigint NOT NULL DEFAULT 1,
    ADD CONSTRAINT dishes_version_positive CHECK (version >= 1);

COMMIT;