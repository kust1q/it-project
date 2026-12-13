#!/usr/bin/env python3
import argparse
import sys
from urllib.error import URLError
from zipfile import BadZipFile

from smoke_catalog import check_catalog
from smoke_client import ADMIN, Client, require
from smoke_reports import check_reports
from smoke_showcase import check_showcase

SUITES = {
    "catalog": check_catalog,
    "showcase": check_showcase,
    "reports": check_reports,
}


def main():
    parser = argparse.ArgumentParser(description="Smoke checks for a running test instance.")
    parser.add_argument("--base-url", default="http://localhost:8080")
    parser.add_argument("--login", default="admin")
    parser.add_argument("--suite", choices=["all", *SUITES], default="all")
    args = parser.parse_args()
    client = Client(args.base_url)

    client.request("GET", "/health", public=True)
    ui, _ = client.request("GET", "/swagger", public=True, raw=True)
    spec = client.request("GET", "/swagger/doc.json", public=True)
    require(b"SwaggerUIBundle" in ui and ADMIN + "/login" in spec["paths"], "Swagger is unavailable")
    client.request("GET", ADMIN + "/me", 401, public=True)
    client.request("POST", ADMIN + "/login", 401, {"login": client.prefix, "password": client.prefix}, public=True)

    checks = SUITES if args.suite == "all" else {args.suite: SUITES[args.suite]}
    with client.session(args.login):
        for name, check in checks.items():
            with client.fixtures():
                check(client)
            print(f"PASS: {name}")
    print("PASS: health, Swagger, authentication and logout")


if __name__ == "__main__":
    try:
        main()
    except (RuntimeError, ValueError, KeyError, TypeError, URLError, OSError, BadZipFile) as error:
        print(f"FAIL: {error}", file=sys.stderr)
        sys.exit(1)
