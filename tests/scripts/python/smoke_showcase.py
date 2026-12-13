from base64 import b64decode
from datetime import datetime, timedelta, timezone

from smoke_client import ADMIN, PUBLIC, require

PNG = b64decode(
    "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+jf2YAAAAASUVORK5CYII="
)
INFO = PUBLIC + "/info"


def check_photo(client, upload_path, kind, **fields):
    photo = client.upload(upload_path, PNG, **fields)
    admin_path = f"{ADMIN}/photos/{kind}/{photo['id']}"
    client.cleanup_paths.append(admin_path)

    for path, is_public in ((photo["url"], True), (admin_path, False)):
        data, headers = client.request("GET", path, raw=True, public=is_public)
        require(data == PNG and headers.get_content_type() == "image/png", "Uploaded photo changed")
    client.request("GET", admin_path, 401, public=True)
    return photo, admin_path


def check_restaurant(client):
    original = client.request("GET", INFO, (200, 404), public=True)
    client.request("PATCH", ADMIN + "/info", 401, {"description": client.prefix}, public=True)
    if "error" in original:
        client.request("PATCH", ADMIN + "/info", 201, {"name": "Smoke restaurant", "address": "Test address"})
        original = client.request("GET", INFO, public=True)

    contacts = [{key: contact[key] for key in ("type", "value")} for contact in original["contacts"]]
    schedule = original["working_time"]
    changed = {
        "description": client.prefix,
        "contacts": [{"type": "email", "value": "smoke@example.test"}],
        "working_time": [{"day_of_week": 1, "open_time": "12:00", "close_time": "23:00"}],
    }
    try:
        client.request("PATCH", ADMIN + "/info", 200, changed)
        info = client.request("GET", INFO, public=True)
        require(info["description"] == client.prefix and info["name"] == original["name"], "Restaurant PATCH failed")
        require([item["value"] for item in info["contacts"]] == ["smoke@example.test"], "Restaurant contacts not replaced")
        require(info["working_time"] == [
            {"day_of_week": 1, "open_time": "12:00:00", "close_time": "23:00:00"}
        ], "Restaurant schedule not replaced")
        client.request("PATCH", ADMIN + "/info", 400, {"contacts": [], "working_time": [
            {"day_of_week": 1, "open_time": "23:00", "close_time": "12:00"}
        ]})
        require(client.request("GET", INFO, public=True)["contacts"] == info["contacts"], "Invalid schedule changed contacts")
        client.request("PATCH", ADMIN + "/info", 200, {"contacts": []})
        cleared = client.request("GET", INFO, public=True)
        require(cleared["contacts"] == [] and cleared["working_time"] == info["working_time"],
                "Empty contacts or omitted schedule interpreted incorrectly")
        photo, admin_photo = check_photo(client, f"{ADMIN}/info/{original['id']}/photos", "restaurant", caption="Smoke")
        require(any(item["id"] == photo["id"] for item in client.request("GET", INFO, public=True)["photos"]), "Restaurant photo missing")
        client.delete_fixture(admin_photo)
        client.request("GET", photo["url"], 404, public=True)
    finally:
        client.request("PATCH", ADMIN + "/info", 200, {
            "description": original["description"], "contacts": contacts, "working_time": schedule,
        })


def home_ids(home):
    signature = {item["id"] for item in home["signature_dishes"]}
    new = {item["id"] for item in home["new_dishes"]}
    dish_of_day = {home["dish_of_day"]["id"]} if home["dish_of_day"] else set()
    require(not (signature & new or signature & dish_of_day or new & dish_of_day), "Duplicate dish across homepage blocks")
    return signature, new, dish_of_day


def check_showcase(client):
    check_restaurant(client)
    category = client.create("categories", {"name": client.prefix + "Showcase"})
    draft = {"category_id": category["id"], "name": client.prefix + "New", "portion_weight": 100, "price": 300}
    new_dish = client.create("dishes", draft)
    signature_dish = client.create("dishes", {**draft, "name": client.prefix + "Signature", "is_signature": True})
    dish_id = signature_dish["id"]
    dish_path = f"{ADMIN}/dishes/{dish_id}"
    public_path = f"{PUBLIC}/dishes/{dish_id}"

    categories = client.request("GET", f"{PUBLIC}/categories?search={client.prefix}", public=True)
    require(any(item["id"] == category["id"] for item in categories), "Public category list omitted fixture")
    home = client.request("GET", PUBLIC + "/home", public=True)
    signature, new, _ = home_ids(home)
    require(dish_id in signature and new_dish["id"] in new, "Homepage omitted new or signature dish")

    photo, photo_path = check_photo(client, dish_path + "/photos", "dishes", is_primary="true")
    now = datetime.now(timezone.utc)
    offer = {
        "name": client.prefix + "Offer", "discount_percent": 20,
        "starts_at": (now - timedelta(hours=1)).isoformat(), "ends_at": (now + timedelta(hours=1)).isoformat(),
        "is_enabled": True, "applies_to_all": False, "dish_ids": [dish_id],
    }
    promotion = client.create("promotions", offer)
    promotion_path = f"{ADMIN}/promotions/{promotion['id']}"
    require(client.request("GET", promotion_path)["dish_ids"] == [dish_id], "Promotion lost its dish")
    promotions = client.request("GET", f"{ADMIN}/promotions?search={client.prefix}")["items"]
    require([item["id"] for item in promotions] == [promotion["id"]], "Promotion search failed")

    published = client.request("GET", public_path, public=True)
    require(published["final_price"] == 240 and published["photos"][0]["is_primary"], "Promotion or primary photo not published")
    require(client.request("GET", f"{PUBLIC}/dishes/{new_dish['id']}", public=True)["final_price"] == 300,
            "Targeted promotion affected another dish")
    client.request("PUT", promotion_path, 200, {**offer, "is_enabled": False})
    require(client.request("GET", public_path, public=True)["final_price"] == 300, "Disabled promotion still applied")

    for change, status in (("stop", "stopped"), ("archive", "archived")):
        client.request("PUT", f"{dish_path}/{change}", 204, {"enabled": True})
        client.request("GET", public_path, 404, public=True)
        client.request("GET", photo["url"], 404, public=True)
        client.request("GET", photo_path, raw=True)
        hidden = client.request("GET", f"{ADMIN}/dishes?category_id={category['id']}&status={status}")["items"]
        require([item["id"] for item in hidden] == [dish_id], f"Admin {status} filter failed")
        visible = client.request("GET", f"{PUBLIC}/dishes?category_id={category['id']}", public=True)["items"]
        require([item["id"] for item in visible] == [new_dish["id"]], "Hidden dish leaked to public menu")
        blocks = home_ids(client.request("GET", PUBLIC + "/home", public=True))
        require(all(dish_id not in block for block in blocks), "Hidden dish leaked to homepage")
        client.request("PUT", f"{dish_path}/{change}", 204, {"enabled": False})
        client.request("GET", public_path, public=True)

    client.delete_fixture(photo_path)
    client.request("GET", photo["url"], 404, public=True)
    client.request("PUT", promotion_path, 200, offer)
    client.delete_fixture(dish_path)
    disabled_promotion = client.request("GET", promotion_path)
    require(not disabled_promotion["is_enabled"] and disabled_promotion["dish_ids"] == [],
            "Deleting the last selected dish did not disable its promotion")
    client.delete_fixture(promotion_path)
    client.request("GET", promotion_path, 404)
