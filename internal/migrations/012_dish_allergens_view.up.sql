BEGIN;

CREATE VIEW dish_allergens_view AS
SELECT DISTINCT
    di.dish_id,
    ia.allergen_id
FROM dish_ingredients AS di
JOIN ingredient_allergens AS ia
    ON ia.ingredient_id = di.ingredient_id;

COMMIT;