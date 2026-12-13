import getpass
import http.cookiejar
import json
import os
from contextlib import contextmanager
from urllib.error import HTTPError
from urllib.request import HTTPCookieProcessor, Request, build_opener
from uuid import uuid4

PUBLIC = "/api/v1/public"
ADMIN = "/api/v1/admin"


def require(condition, message):
    if not condition:
        raise RuntimeError(message)


class Client:
    def __init__(self, base_url):
        self.base_url = base_url.rstrip("/")
        self.cookies = http.cookiejar.CookieJar()
        self.admin = build_opener(HTTPCookieProcessor(self.cookies))
        self.public = build_opener()
        self.prefix = "smoke_" + uuid4().hex + "_"
        self.cleanup_paths = []

    def request(self, method, path, status=200, body=None, *, public=False, headers=None, raw=False):
        headers = dict(headers or {})
        if isinstance(body, dict):
            headers["Content-Type"] = "application/json"
            body = json.dumps(body).encode()
        request = Request(self.base_url + path, data=body, headers=headers, method=method)
        opener = self.public if public else self.admin
        try:
            response = opener.open(request, timeout=15)
        except HTTPError as error:
            response = error
        with response:
            data = response.read()
            expected = status if isinstance(status, tuple) else (status,)
            if response.code not in expected:
                details = data[:300].decode("utf-8", errors="replace")
                raise RuntimeError(f"{method} {path}: expected HTTP {status}, got {response.code}: {details}")
            if raw:
                return data, response.headers
            return json.loads(data) if data else None

    @contextmanager
    def session(self, login):
        password = os.environ.get("SMOKE_PASSWORD") or getpass.getpass("Пароль администратора: ")
        self.request("POST", ADMIN + "/login", 204, {"login": login, "password": password})
        cookies = [c for c in self.cookies if c.name == "admin_session"]
        try:
            require(len(cookies) == 1, "Missing admin_session cookie")
            require(self.request("GET", ADMIN + "/me")["login"] == login, "Wrong authenticated admin")
            yield
        finally:
            self.request("POST", ADMIN + "/logout", 204)
        self.request("GET", ADMIN + "/me", 401, public=True,
                     headers={"Cookie": f"{cookies[0].name}={cookies[0].value}"})

    @contextmanager
    def fixtures(self):
        try:
            yield
        finally:
            errors = []
            for path in reversed(self.cleanup_paths):
                try:
                    self.request("DELETE", path, 204)
                except (RuntimeError, OSError) as error:
                    errors.append(str(error))
            self.cleanup_paths.clear()
            require(not errors, "Fixture cleanup failed: " + "; ".join(errors))

    def create(self, resource, body):
        path = f"{ADMIN}/{resource}"
        item = self.request("POST", path, 201, body)
        self.cleanup_paths.append(f"{path}/{item['id']}")
        return item

    def delete_fixture(self, path):
        self.request("DELETE", path, 204)
        self.cleanup_paths.remove(path)

    def patch_dish(self, path, body, status=200):
        version = self.request("GET", path)["version"]
        return self.request("PATCH", path, status, {**body, "version": version})

    def upload(self, path, data, **fields):
        boundary = uuid4().hex
        parts = [
            f'--{boundary}\r\nContent-Disposition: form-data; name="{name}"\r\n\r\n{value}\r\n'.encode()
            for name, value in fields.items()
        ]
        parts.extend([
            f'--{boundary}\r\nContent-Disposition: form-data; name="file"; filename="smoke.png"\r\n'
            'Content-Type: image/png\r\n\r\n'.encode(),
            data,
            f'\r\n--{boundary}--\r\n'.encode(),
        ])
        return self.request("POST", path, 201, b"".join(parts),
                            headers={"Content-Type": f"multipart/form-data; boundary={boundary}"})
