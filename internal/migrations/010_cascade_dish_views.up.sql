BEGIN;

ALTER TABLE dish_views ADD CONSTRAINT dish_views_dish_id_fkey
    FOREIGN KEY (dish_id) REFERENCES dishes(id) ON DELETE CASCADE;

COMMIT;
