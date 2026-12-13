import csv
from datetime import datetime, timedelta, timezone
from io import BytesIO, StringIO
from urllib.parse import urlencode
from zipfile import ZipFile

from smoke_client import ADMIN, PUBLIC, require

REPORTS = ADMIN + "/reports"


def report_path(name, **filters):
    return f"{REPORTS}/{name}?{urlencode(filters)}"


def check_exports(client, path):
    media_types = {
        "csv": "text/csv",
        "xlsx": "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
        "ods": "application/vnd.oasis.opendocument.spreadsheet",
    }
    for format_name, mime in media_types.items():
        data, headers = client.request("GET", f"{path}&format={format_name}", raw=True)
        require(headers.get_content_type() == mime, f"Wrong content type for {format_name}: {path}")
        filename = headers.get_filename("")
        require(headers.get_content_disposition() == "attachment" and filename.endswith(f".{format_name}"),
                f"Missing attachment for {format_name}: {path}")
        if format_name == "csv":
            rows = list(csv.reader(StringIO(data.decode("utf-8-sig")), delimiter=";"))
            require(len(rows) >= 2 and len(rows[0]) > 1 and len(rows[0]) == len(rows[1]), f"Invalid CSV: {path}")
        else:
            with ZipFile(BytesIO(data)) as archive:
                entry = "xl/workbook.xml" if format_name == "xlsx" else "content.xml"
                require(bool(archive.read(entry)), f"Missing {entry}: {path}")


def check_reports(client):
    category = client.create("categories", {"name": client.prefix + "Reports"})
    allergen = client.create("allergens", {"name": client.prefix + "Reports"})
    ingredient = client.create("ingredients", {
        "name": client.prefix + "Reports", "calories": 200, "protein": 10, "fat": 5,
        "carbohydrates": 25, "allergen_ids": [allergen["id"]],
    })
    dish = client.create("dishes", {
        "category_id": category["id"], "name": client.prefix + "Reports", "portion_weight": 50,
        "price": 300, "ingredients": [{"ingredient_id": ingredient["id"], "weight": 50}],
    })
    dish_id = dish["id"]
    today = datetime.now(timezone(timedelta(hours=3))).date()
    period = {"from": today - timedelta(days=1), "to": today + timedelta(days=1)}
    public_dish = f"{PUBLIC}/dishes/{dish_id}"
    views = report_path("views", **period, dish_id=dish_id)
    popularity = report_path("popularity", **period, category_id=category["id"], min_category_views=2)
    composition = report_path("menu-composition", category_id=category["id"], min_calories=100, max_calories=100)
    allergens = report_path("allergens", category_id=category["id"], allergen_id=allergen["id"])
    ingredients = report_path("ingredients", ingredient_id=ingredient["id"])
    audit = report_path("audit", **period, entity_type="dishes", entity_id=dish_id, operation="UPDATE")

    for path in (views, popularity, composition, allergens, ingredients, audit):
        client.request("GET", path, 401, public=True)
    client.request("GET", views + "&format=unknown", 400)
    daily = client.request("GET", views)
    require(daily["meta"]["refreshed_at"] and [row["views"] for row in daily["periods"]] == [0, 0, 0],
            "New dish should have zero materialized views before the first visit")
    client.request("GET", public_dish, public=True)
    client.request("GET", public_dish, public=True)
    stats = client.request("GET", popularity)["items"]
    require(len(stats) == 1 and stats[0]["dish_id"] == dish_id and stats[0]["views"] == 2
            and stats[0]["rank_position"] == 1 and stats[0]["category_views"] == 2, "View events or category ranking mismatch")
    menu = client.request("GET", composition)["items"]
    require(len(menu) == 1 and menu[0]["dish_id"] == dish_id and menu[0]["calories"] == 100
            and [row["id"] for row in menu[0]["allergens"]] == [allergen["id"]], "Menu composition mismatch")
    prevalence = client.request("GET", allergens)["items"]
    require(len(prevalence) == 1 and prevalence[0]["dish_count"] == 1 and prevalence[0]["dish_share_percent"] == 100,
            "Allergen prevalence mismatch")
    usage = client.request("GET", ingredients)["items"]
    require(len(usage) == 1 and [row["id"] for row in usage[0]["dishes"]] == [dish_id], "Ingredient usage mismatch")
    client.patch_dish(f"{ADMIN}/dishes/{dish_id}", {"price": 310})
    changes = client.request("GET", audit)["items"]
    require(len(changes) == 1 and changes[0]["old_data"]["price"] == 300 and changes[0]["new_data"]["price"] == 310,
            "Audit did not capture the price change")

    for path in (views, popularity, composition, allergens, ingredients, audit):
        check_exports(client, path)
