#!/usr/bin/env python3
"""Smoke check against the local Compose API; creates and removes only its own fixtures."""

import getpass
import http.cookiejar
import json
import sys
import urllib.error
import urllib.request
import uuid

BASE_URL = "http://localhost:8080"
ADMIN = "/api/v1/admin"


def require(condition, message):
    if not condition:
        raise RuntimeError(message)


def request(opener, method, path, expected, body=None, cookie=None):
    headers = {"Accept": "application/json"}
    data = None
    if body is not None:
        headers["Content-Type"] = "application/json"
        data = json.dumps(body).encode("utf-8")
    if cookie is not None:
        headers["Cookie"] = cookie
    req = urllib.request.Request(
        BASE_URL + path, data=data, headers=headers, method=method
    )
    try:
        with opener.open(req, timeout=10) as response:
            status, raw = response.status, response.read()
    except urllib.error.HTTPError as error:
        status, raw = error.code, error.read()
    if status != expected:
        raise RuntimeError(f"{method} {path}: HTTP {status}, expected {expected}")
    return json.loads(raw) if raw else None


def main():
    prefix = "smoke_catalog_" + uuid.uuid4().hex + "_"
    jar = http.cookiejar.CookieJar()
    authenticated = urllib.request.build_opener(urllib.request.HTTPCookieProcessor(jar))
    anonymous = urllib.request.build_opener()
    fixtures = []
    request(anonymous, "GET", "/health", 200)
    for resource in ("categories", "allergens", "ingredients"):
        request(anonymous, "GET", ADMIN + "/" + resource, 401)
    login = input("Логин администратора: ")
    password = getpass.getpass("Пароль: ")
    try:
        request(
            authenticated,
            "POST",
            ADMIN + "/login",
            204,
            {"login": login, "password": password},
        )
    finally:
        del password
    cookie = next((c for c in jar if c.name == "admin_session"), None)
    require(cookie is not None, "Missing admin_session cookie")
    stale_cookie = cookie.name + "=" + cookie.value
    request(authenticated, "GET", ADMIN + "/me", 200)

    def create(resource, body):
        item = request(authenticated, "POST", ADMIN + "/" + resource, 201, body)
        item_path = f"{ADMIN}/{resource}/{item['id']}"
        fixtures.append(item_path)
        return item, item_path

    def patch_dish(path, body, expected=200):
        current = request(authenticated, "GET", path, 200)
        payload = {**body, "version": current["version"]}
        return request(authenticated, "PATCH", path, expected, payload)

    try:
        category, category_path = create("categories", {"name": prefix + "Category"})
        allergen, allergen_path = create("allergens", {"name": prefix + "Allergen"})
        ingredient, ingredient_path = create(
            "ingredients",
            {
                "name": prefix + "Ingredient",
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
                "name": prefix + "Dish",
                "portion_weight": 100,
                "price": 300,
                "ingredients": [{"ingredient_id": ingredient["id"], "weight": 100}],
            },
        )
        for path in (category_path, allergen_path, ingredient_path, dish_path):
            request(authenticated, "GET", path, 200)
            request(anonymous, "GET", path, 401)
        for path, code in (
            (category_path, "category_in_use"),
            (allergen_path, "allergen_in_use"),
            (ingredient_path, "ingredient_in_use"),
        ):
            result = request(authenticated, "DELETE", path, 409)
            require(result["error"]["code"] == code, "Wrong error code for " + path)
        updated = request(
            authenticated,
            "PATCH",
            ingredient_path,
            200,
            {"calories": 200, "allergen_ids": []},
        )
        require(updated["allergens"] == [], "Allergen links were not cleared")
        public_dish = request(anonymous, "GET", f"/api/v1/dishes/{dish['id']}", 200)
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
        public_path = f"/api/v1/dishes/{dish['id']}"
        request(anonymous, "PATCH", dish_path, 401, {"nutrition": manual})
        patch_dish(dish_path, {"nutrition": manual})
        require(
            request(anonymous, "GET", public_path, 200)["nutrition"] == manual,
            "Manual nutrition was not published",
        )
        request(authenticated, "PATCH", ingredient_path, 200, {"calories": 300})
        require(
            request(anonymous, "GET", public_path, 200)["nutrition"] == manual,
            "Ingredient edit changed manual nutrition",
        )
        patch_dish(
            dish_path,
            {"price": 999, "nutrition": {"is_manual": True, "calories": 1}},
            expected=400,
        )
        unchanged = request(authenticated, "GET", dish_path, 200)
        require(
            unchanged["price"] == 300 and unchanged["nutrition"] == manual,
            "Invalid nutrition request changed the dish",
        )
        patch_dish(dish_path, {"nutrition": {"is_manual": False}})
        automatic = request(authenticated, "GET", dish_path, 200)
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
            "manual_nutrition" not in request(anonymous, "GET", public_path, 200),
            "Saved manual settings were exposed to visitors",
        )
        patch_dish(dish_path, {"ingredients": []})
        cleared = request(authenticated, "GET", dish_path, 200)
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
        patch_dish(dish_path, {"nutrition": automatic["manual_nutrition"]})
        require(
            request(anonymous, "GET", public_path, 200)["nutrition"] == manual,
            "Previously saved manual values could not be restored",
        )
    finally:
        cleanup_errors = []
        for path in reversed(fixtures):
            try:
                request(authenticated, "DELETE", path, 204)
            except Exception as error:
                cleanup_errors.append(str(error))
        try:
            request(authenticated, "POST", ADMIN + "/logout", 204)
        except Exception as error:
            cleanup_errors.append(str(error))
        if cleanup_errors:
            raise RuntimeError(
                "Fixture cleanup/logout failed: " + "; ".join(cleanup_errors)
            )
    request(anonymous, "GET", ADMIN + "/me", 401, cookie=stale_cookie)
    print(
        "PASS: protected catalog routes, real session, CRUD conflicts, live nutrition/allergens, nutrition modes, logout"
    )


if __name__ == "__main__":
    try:
        main()
    except (RuntimeError, urllib.error.URLError, KeyError, ValueError) as error:
        print(f"FAIL: {error}", file=sys.stderr)
        sys.exit(1)
