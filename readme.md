# Информационная система ресторана Claude Monet

При первом запуске скопируйте шаблон и сгенерируйте пароль приложения.

```bash
cp .env.example .env
openssl rand -hex 24
```

Вставьте полученный пароль в строку `POSTGRES_APP_PASSWORD=` в файле `.env` и запустите приложение.

```bash
make up
```

Для демонстрации загрузите демоданные в пустую БД до создания администратора (при стандартных настройках `.env.example`).

```bash
SEED_DATABASE_URL="postgres://postgres:password@localhost:6432/postgres?sslmode=disable" go run ./cmd/seed -mode demo
```

Создайте администратора и введите логин и пароль по запросу.

```bash
make create-admin
```

Откройте [Swagger](http://localhost:8080/swagger/index.html).
Для просмотра меню выполните `GET /api/v1/public/dishes`.
Для демонстрации отчётов авторизуйтесь через `POST /api/v1/admin/login` и выполните `GET /api/v1/admin/reports/popularity` с параметрами `from=2026-11-01` и `to=2026-11-30`.
