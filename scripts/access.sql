\getenv app_password POSTGRES_APP_PASSWORD

BEGIN;

DO $$
BEGIN
    IF current_user = 'restaurant_app' THEN
        RAISE EXCEPTION 'Database owner and application must use different roles';
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'restaurant_app') THEN
        CREATE ROLE restaurant_app;
    END IF;
END
$$;

ALTER ROLE restaurant_app LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION NOBYPASSRLS
    PASSWORD :'app_password';

SELECT format('GRANT CONNECT ON DATABASE %I TO restaurant_app', current_database()) \gexec
GRANT USAGE ON SCHEMA public TO restaurant_app;

SET LOCAL search_path = pg_catalog, public;

GRANT SELECT, INSERT, UPDATE, DELETE ON
    categories, dishes, ingredients, allergens, promotions, dish_photos, dish_of_day
    TO restaurant_app;

GRANT SELECT, INSERT, DELETE ON
    dish_ingredients, ingredient_allergens, promotion_dishes,
    restaurant_contacts, restaurant_working_time, restaurant_photos
    TO restaurant_app;
GRANT UPDATE (weight) ON dish_ingredients TO restaurant_app;

GRANT SELECT, INSERT, UPDATE ON restaurant, dish_nutrition TO restaurant_app;
GRANT SELECT (id, login, password_hash, is_active) ON admins TO restaurant_app;
GRANT SELECT ON dish_nutrition_view, dish_allergens_view, daily_dish_views,
    daily_dish_views_refresh, dish_views, audit_log TO restaurant_app;
GRANT INSERT (dish_id) ON dish_views TO restaurant_app;
GRANT INSERT (admin_id, entity_type, entity_id, operation, old_data, new_data)
    ON audit_log TO restaurant_app;

REVOKE EXECUTE ON PROCEDURE public.refresh_daily_dish_views() FROM PUBLIC;
ALTER PROCEDURE public.refresh_daily_dish_views() SECURITY DEFINER
    SET search_path = pg_catalog, public, pg_temp;
GRANT EXECUTE ON PROCEDURE public.refresh_daily_dish_views() TO restaurant_app;

COMMIT;
