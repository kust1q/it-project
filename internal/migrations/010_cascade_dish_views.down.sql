BEGIN;

ALTER TABLE dish_views DROP CONSTRAINT IF EXISTS dish_views_dish_id_fkey;

COMMIT;
