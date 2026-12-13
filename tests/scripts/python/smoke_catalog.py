from smoke_client import ADMIN, PUBLIC, require


def check_catalog(client):
    def create(resource, body):
        item = client.create(resource, body)
        return item, f"{ADMIN}/{resource}/{item['id']}"

    category, category_path = create("categories", {"name": client.prefix + "Category"})
    allergen, allergen_path = create("allergens", {"name": client.prefix + "Allergen"})
    ingredient, ingredient_path = create(
        "ingredients",
        {
            "name": client.prefix + "Ingredient",
            "calories": 100,
            "protein": 10,
            "fat": 5,
            "carbohydrates": 20,
            "allergen_ids": [allergen["id"]],
        },
    )
    dish, dish_path = create(
        "dishes",
        {
            "category_id": category["id"],
            "name": client.prefix + "Dish",
            "portion_weight": 100,
            "price": 300,
            "ingredients": [{"ingredient_id": ingredient["id"], "weight": 100}],
        },
    )
    for path in (category_path, allergen_path, ingredient_path, dish_path):
        client.request("GET", path, 200)
        client.request("GET", path, 401, public=True)
    for resource, item in (("categories", category), ("allergens", allergen),
                           ("ingredients", ingredient), ("dishes", dish)):
        page = client.request("GET", f"{ADMIN}/{resource}?search={client.prefix}&sort=name&page=1&limit=1")
        require([entry["id"] for entry in page["items"]] == [item["id"]], f"{resource} filters failed")
    client.request("PATCH", category_path, 200, {"position": 2})
    client.request("PATCH", allergen_path, 200, {"name": client.prefix + "Renamed"})
    category_info = client.request("GET", f"{PUBLIC}/categories/{category['id']}", public=True)
    require(category_info["position"] == 2, "Public category has not been updated")
    for path, code in (
        (category_path, "category_in_use"),
        (allergen_path, "allergen_in_use"),
        (ingredient_path, "ingredient_in_use"),
    ):
        result = client.request("DELETE", path, 409)
        require(result["error"]["code"] == code, "Wrong error code for " + path)
    updated = client.request(
        "PATCH",
        ingredient_path,
        200,
        {"calories": 200, "allergen_ids": []},
    )
    require(updated["allergens"] == [], "Allergen links were not cleared")
    public_dish = client.request("GET", f"{PUBLIC}/dishes/{dish['id']}", public=True)
    require(
        public_dish["nutrition"]["calories"] == 200
        and public_dish["allergens"] == [],
        "Public dish does not reflect ingredient changes",
    )

    manual = {
        "is_manual": True,
        "calories": 123.45,
        "protein": 0,
        "fat": 5.5,
        "carbohydrates": 20,
    }
    public_path = f"{PUBLIC}/dishes/{dish['id']}"
    client.request("PATCH", dish_path, 401, {"nutrition": manual}, public=True)
    client.patch_dish(dish_path, {"nutrition": manual})
    require(
        client.request("GET", public_path, public=True)["nutrition"] == manual,
        "Manual nutrition was not published",
    )
    client.request("PATCH", ingredient_path, 200, {"calories": 300})
    require(
        client.request("GET", public_path, public=True)["nutrition"] == manual,
        "Ingredient edit changed manual nutrition",
    )
    client.patch_dish(
        dish_path,
        {"price": 999, "nutrition": {"is_manual": True, "calories": 1}},
        status=400,
    )
    unchanged = client.request("GET", dish_path, 200)
    require(
        unchanged["price"] == 300 and unchanged["nutrition"] == manual,
        "Invalid nutrition request changed the dish",
    )
    client.patch_dish(dish_path, {"nutrition": {"is_manual": False}})
    automatic = client.request("GET", dish_path, 200)
    require(
        automatic["nutrition"]
        == {
            "is_manual": False,
            "calories": 300,
            "protein": 10,
            "fat": 5,
            "carbohydrates": 20,
        },
        "Automatic calculation did not use current ingredients",
    )
    require(
        automatic["manual_nutrition"] == manual, "Saved manual nutrition was lost"
    )
    require(
        "manual_nutrition" not in client.request("GET", public_path, public=True),
        "Saved manual settings were exposed to visitors",
    )
    client.patch_dish(dish_path, {"ingredients": []})
    cleared = client.request("GET", dish_path, 200)
    require(cleared["ingredients"] == [], "Dish composition was not cleared")
    require(
        cleared["nutrition"]
        == {
            "is_manual": False,
            "calories": 0,
            "protein": 0,
            "fat": 0,
            "carbohydrates": 0,
        },
        "Empty composition did not produce zero nutrition",
    )
    client.patch_dish(dish_path, {"nutrition": automatic["manual_nutrition"]})
    require(
        client.request("GET", public_path, public=True)["nutrition"] == manual,
        "Previously saved manual values could not be restored",
    )
    request_version = client.request("GET", dish_path)["version"]
    client.request("PATCH", dish_path, 200, {"version": request_version, "price": 300})
    require(client.request("GET", dish_path)["version"] == request_version, "Unchanged edit increased version")
    client.request("PATCH", dish_path, 200, {"version": request_version, "price": 400})
    client.request("PATCH", dish_path, 409, {"version": request_version, "price": 500})
