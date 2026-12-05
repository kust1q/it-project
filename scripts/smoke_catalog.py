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
        request(authenticated, "PATCH", dish_path, 200, {"ingredients": []})
        cleared = request(authenticated, "GET", dish_path, 200)
        require(cleared["ingredients"] == [], "Dish composition was not cleared")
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
        "PASS: protected catalog routes, real session, CRUD conflicts, live nutrition/allergens, logout"
    )


if __name__ == "__main__":
    try:
        main()
    except (RuntimeError, urllib.error.URLError, KeyError, ValueError) as error:
        print(f"FAIL: {error}", file=sys.stderr)
        sys.exit(1)
