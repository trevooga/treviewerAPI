# treviewerAPI

[![CI](https://github.com/trevooga/treviewerAPI/actions/workflows/ci.yml/badge.svg)](https://github.com/trevooga/treviewerAPI/actions/workflows/ci.yml)
[![Release](https://github.com/trevooga/treviewerAPI/actions/workflows/release.yml/badge.svg)](https://github.com/trevooga/treviewerAPI/actions/workflows/release.yml)
[![Maintainability](https://qlty.sh/gh/trevooga/projects/treviewerAPI/maintainability.svg)](https://qlty.sh/gh/trevooga/projects/treviewerAPI)
[![Code Coverage](https://qlty.sh/gh/trevooga/projects/treviewerAPI/coverage.svg)](https://qlty.sh/gh/trevooga/projects/treviewerAPI)
[![Go Report Card](https://goreportcard.com/badge/github.com/trevooga/treviewerAPI)](https://goreportcard.com/report/github.com/trevooga/treviewerAPI)
![Go](https://img.shields.io/badge/go-1.26-00ADD8?logo=go)

Backend онлайн-кинотеатра **treviewer** на Go (Gin). API отдаёт каталог фильмов из
[poiskkino.dev](https://poiskkino.dev) (бывший kinopoisk.dev), ссылку на видеоплеер
[kinodivbox](https://kinodivbox.github.io), а также ведёт пользователей, избранное, оценки,
друзей и комментарии в PostgreSQL. Ответы о фильмах кэшируются в Redis.

Фронтенд: [Treviewer_Front](https://github.com/trevooga/Treviewer_Front).

---

## Содержание

- [Возможности](#возможности)
- [Архитектура](#архитектура)
- [Требования](#требования)
- [Быстрый старт (локально)](#быстрый-старт-локально)
- [Конфигурация (.env)](#конфигурация-env)
- [Запуск в Docker](#запуск-в-docker)
- [Деплой на сервер](#деплой-на-сервер)
- [Формат ответов и ошибок](#формат-ответов-и-ошибок)
- [Аутентификация](#аутентификация)
- [Эндпоинты](#эндпоинты)
  - [Служебные](#служебные)
  - [Фильмы](#фильмы)
  - [Аккаунт](#аккаунт)
  - [Профиль текущего пользователя](#профиль-текущего-пользователя)
  - [Избранное](#избранное)
  - [Оценки](#оценки)
  - [Друзья](#друзья)
  - [Комментарии](#комментарии)
- [Ограничения и валидация](#ограничения-и-валидация)
- [Тесты](#тесты)
- [CI/CD и релизы](#cicd-и-релизы)
- [Структура проекта](#структура-проекта)
- [Частые проблемы](#частые-проблемы)

---

## Возможности

- Поиск фильмов с фильтрами по году, рейтингу, жанрам, странам и типу, сортировка и пагинация.
- Подробная карточка фильма: описание, рейтинги, постер, жанры, страны, актёры.
- Ссылка на онлайн-плеер kinodivbox для любого фильма по ID Кинопоиска.
- Регистрация и вход по логину и паролю (bcrypt + JWT).
- Избранное, оценки 1–10, друзья, комментарии к фильмам.
- Кэш фильмов в Redis и защита от одновременных одинаковых запросов (singleflight).
- Rate limiting по IP (общий и отдельный, более строгий, для входа/регистрации).
- CORS, заголовки безопасности, request id в каждом ответе, структурные логи (`slog`).
- Миграции БД применяются автоматически при старте.

## Архитектура

```text
Браузер ──► Apache/nginx (HTTPS, статика фронта, прокси /api) ──► treviewerAPI :8080
                                                                     │
                                       ┌─────────────────────────────┼──────────────────────┐
                                       ▼                             ▼                      ▼
                                  PostgreSQL                       Redis           api.poiskkino.dev
                         (пользователи, избранное,           (кэш фильмов)         (данные о фильмах)
                          оценки, друзья, комментарии)
```

Слои внутри приложения: `router` → `middleware` → `handler` → `service` → `repository` / `client` / `cache`.

## Требования

| Компонент  | Версия            | Зачем                                        |
| ---------- | ----------------- | -------------------------------------------- |
| Go         | 1.26+             | сборка и запуск без Docker                   |
| PostgreSQL | 14+               | пользователи и социальные данные             |
| Redis      | 6+                | кэш фильмов                                  |
| Docker     | 24+ (опционально) | запуск в контейнере                          |
| API-ключ   | —                 | [poiskkino.dev](https://poiskkino.dev), бесплатный тариф подходит |

## Быстрый старт (локально)

```bash
# 1. Клонировать репозиторий
git clone https://github.com/trevooga/treviewerAPI.git
cd treviewerAPI

# 2. Создать файл с настройками и заполнить его (см. раздел «Конфигурация»)
cp .env.example .env

# 3. Поднять PostgreSQL и Redis (если их ещё нет) — например, через Docker
docker run -d --name treviewer-pg -e POSTGRES_USER=treviewer -e POSTGRES_PASSWORD=change-me \
  -e POSTGRES_DB=treviewer -p 5432:5432 postgres:17-alpine
docker run -d --name treviewer-redis -p 6379:6379 redis:7-alpine

# 4. Запустить API
go run ./cmd/server
```

API читает переменные окружения процесса. Файл `.env` подхватывается автоматически,
если он лежит в рабочей директории; в Docker он передаётся через `--env-file`.

Проверка:

```bash
curl http://localhost:8080/health
# {"data":{"status":"ok"},"request_id":"..."}
```

## Конфигурация (.env)

Полный шаблон — в файле [`.env.example`](.env.example). Скопируйте его в `.env` и **обязательно**
измените строки, помеченные `ИЗМЕНИТЕ`. Файл `.env` в git не попадает.

| Переменная              | По умолчанию                         | Обязательно менять | Описание |
| ----------------------- | ------------------------------------ | :----------------: | -------- |
| `SERVER_HOST`           | `0.0.0.0`                            |                    | Адрес, на котором слушает API. |
| `SERVER_PORT`           | `8080`                               |                    | Порт API внутри процесса/контейнера. |
| `DATABASE_URL`          | `127.0.0.1`                          | ✅                 | **Хост** PostgreSQL (не DSN). Из Docker на той же машине — `host.docker.internal`. |
| `DATABASE_PORT`         | `5432`                               |                    | Порт PostgreSQL. |
| `DATABASE_USER`         | `postgres`                           | ✅                 | Пользователь БД. |
| `DATABASE_PASSWORD`     | `postgres`                           | ✅                 | Пароль БД. |
| `DATABASE_DB`           | `postgres`                           | ✅                 | Имя базы. |
| `DATABASE_MIN_POOLSIZE` | `10`                                 |                    | Минимум соединений в пуле. |
| `DATABASE_MAX_POOLSIZE` | `30`                                 |                    | Максимум соединений в пуле. |
| `JWT_SECRET`            | —                                    | ✅                 | Секрет подписи токенов, **минимум 32 байта**. `openssl rand -hex 32`. |
| `JWT_TTL`               | `24h`                                |                    | Срок жизни токена (`30m`, `12h`, `72h`…). |
| `USERNAME_HASH_KEY`     | —                                    | ✅                 | Ключ хеширования логинов, **минимум 16 байт**, отличается от `JWT_SECRET`. **Не меняйте после запуска** — пользователи не смогут войти. |
| `CORS_ALLOWED_ORIGINS`  | `http://localhost:3000`              | ✅                 | Origin фронтенда через запятую, без `/` в конце, например `https://example.com`. `*` — разрешить всем (не для production). |
| `RATE_LIMIT_REQUESTS`   | `100`                                |                    | Сколько запросов разрешено одному IP за окно. |
| `RATE_LIMIT_WINDOW`     | `1m`                                 |                    | Длина окна rate limit. |
| `KINOPOISK_API_KEY`     | —                                    | ✅                 | Ключ [poiskkino.dev](https://poiskkino.dev). |
| `KINOPOISK_BASE_URL`    | `https://api.poiskkino.dev`          |                    | Базовый адрес API Кинопоиска. Старый `api.kinopoisk.dev` отвечает редиректом и приводит к таймаутам. |
| `PLEER_BASE_URL`        | `https://kinodivbox.github.io/iframe`|                    | Базовый адрес плеера, итоговая ссылка: `<PLEER_BASE_URL>?id=<id>`. |
| `REDIS_ADDR`            | `127.0.0.1:6379`                     | ✅                 | Адрес Redis. Из Docker — `host.docker.internal:6379`. |
| `REDIS_PASSWORD`        | пусто                                |                    | Пароль Redis, если задан. |
| `REDIS_DB`              | `0`                                  |                    | Номер базы Redis. |
| `REDIS_POOL_SIZE`       | `20`                                 |                    | Размер пула Redis. |
| `REDIS_MIN_IDLE_CONNS`  | `5`                                  |                    | Минимум простаивающих соединений. |
| `REDIS_DIAL_TIMEOUT`    | `5s`                                 |                    | Таймаут подключения к Redis. |
| `REDIS_READ_TIMEOUT`    | `2s`                                 |                    | Таймаут чтения. |
| `REDIS_WRITE_TIMEOUT`   | `2s`                                 |                    | Таймаут записи. |
| `MOVIE_CACHE_TTL`       | `30m`                                |                    | Сколько хранить фильм в кэше. |
| `GIN_MODE`              | `debug`                              | ✅                 | В production — `release`. |

Сгенерировать секреты:

```bash
echo "JWT_SECRET=$(openssl rand -hex 32)"
echo "USERNAME_HASH_KEY=$(openssl rand -hex 16)"
```

> ⚠️ Никогда не коммитьте `.env`, ключи и адреса своих серверов. Всё секретное — только в `.env`
> на сервере или в GitHub Secrets.

## Запуск в Docker

### Собрать образ самостоятельно

```bash
docker build -t treviewer-api:latest .
docker run -d --name treviewer-api \
  --env-file .env \
  --add-host=host.docker.internal:host-gateway \
  -p 127.0.0.1:9999:8080 \
  --restart unless-stopped \
  treviewer-api:latest
```

- `--add-host=host.docker.internal:host-gateway` нужен на Linux, чтобы контейнер видел PostgreSQL и Redis,
  установленные на самом сервере (тогда в `.env`: `DATABASE_URL=host.docker.internal`, `REDIS_ADDR=host.docker.internal:6379`).
- `-p 127.0.0.1:9999:8080` публикует порт **только на localhost**: снаружи API доступен лишь через reverse proxy.
  Docker публикует порты в обход `ufw`, поэтому `127.0.0.1:` важен.

### Взять готовый образ из релиза

Каждый пуш в `main` публикует [релиз](https://github.com/trevooga/treviewerAPI/releases) с файлом
`treviewer-api-vX.Y.Z.tar`:

```bash
# скачайте .tar из раздела Releases, затем:
docker load -i treviewer-api-v1.0.N.tar
docker run -d --name treviewer-api --env-file .env \
  --add-host=host.docker.internal:host-gateway \
  -p 127.0.0.1:9999:8080 --restart unless-stopped treviewer-api:latest
```

### docker compose (API + PostgreSQL + Redis)

```bash
cp docker-compose.example.yml docker-compose.yml
cp .env.example .env   # заполните
docker compose up -d --build
docker compose logs -f api
```

### Обновление контейнера

```bash
docker stop treviewer-api && docker rm treviewer-api
docker load -i treviewer-api-v1.0.N.tar      # или docker build ...
docker run -d --name treviewer-api ...       # та же команда, что выше
```

## Деплой на сервер

Рекомендуемая схема: фронтенд и API на **одном домене**, reverse proxy отдаёт статику и проксирует `/api/`
и `/health` на контейнер. Так не нужен CORS и нет проблем с mixed content (HTTPS-страница → HTTP-API).

### Apache

```bash
a2enmod proxy proxy_http headers rewrite ssl
```

`/etc/apache2/sites-available/treviewer.conf`:

```apache
<VirtualHost *:80>
    ServerName example.com
    DocumentRoot /var/www/treviewer

    <Directory /var/www/treviewer>
        Options -Indexes
        AllowOverride None
        Require all granted
        FallbackResource /index.html
    </Directory>

    ProxyPreserveHost On
    ProxyTimeout 30
    ProxyPass        /api/   http://127.0.0.1:9999/api/
    ProxyPassReverse /api/   http://127.0.0.1:9999/api/
    ProxyPass        /health http://127.0.0.1:9999/health
    ProxyPassReverse /health http://127.0.0.1:9999/health

    <FilesMatch "\.(js|css|html)$">
        Header set Cache-Control "no-cache"
    </FilesMatch>
</VirtualHost>
```

```bash
a2ensite treviewer && apache2ctl configtest && systemctl reload apache2
certbot --apache -d example.com
```

> Проверьте `apache2ctl -S`: если домен уже описан в другом vhost, Apache будет отдавать его, а не ваш.

### nginx

```nginx
server {
    listen 80;
    server_name example.com;
    root /var/www/treviewer;
    index index.html;

    location / { try_files $uri $uri/ /index.html; }

    location /api/ {
        proxy_pass http://127.0.0.1:9999;
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
    }

    location = /health { proxy_pass http://127.0.0.1:9999; }
}
```

## Формат ответов и ошибок

Успешный ответ всегда обёрнут в `data`:

```json
{
  "data": { "...": "..." },
  "request_id": "9388fbc3-b983-45ff-9af4-f5dfbfee9c54"
}
```

Ошибка:

```json
{
  "error": {
    "code": "INVALID_MOVIE_ID",
    "message": "Movie ID must be a positive integer",
    "request_id": "9388fbc3-b983-45ff-9af4-f5dfbfee9c54"
  }
}
```

`request_id` также приходит в заголовке `X-Request-Id` — по нему удобно искать запрос в логах.
Ответы `204 No Content` тела не имеют.

| HTTP | Коды ошибок | Когда |
| ---- | ----------- | ----- |
| 400  | `INVALID_ID`, `INVALID_MOVIE_ID`, `INVALID_PAGE`, `INVALID_LIMIT`, `INVALID_YEAR*`, `INVALID_RATING*`, `INVALID_MOVIE_TYPE`, `INVALID_SORT`, `TOO_MANY_GENRES`, `TOO_MANY_COUNTRIES`, `INVALID_JSON`, `INVALID_INPUT` | Неверные параметры или тело запроса |
| 401  | `UNAUTHORIZED`, `INVALID_CREDENTIALS` | Нет/просрочен токен, неверный логин или пароль |
| 404  | `NOT_FOUND`, `MOVIE_NOT_FOUND` | Объект не найден |
| 409  | `ALREADY_EXISTS` | Логин занят, пользователь уже в друзьях |
| 413  | `REQUEST_TOO_LARGE` | Тело больше 1 МиБ |
| 429  | `RATE_LIMIT_EXCEEDED` | Превышен лимит запросов |
| 500  | `INTERNAL_ERROR` | Внутренняя ошибка (подробности — в логах по `request_id`) |
| 502  | `MOVIE_PROVIDER_ERROR`, `MOVIE_PROVIDER_AUTH_ERROR`, `MOVIE_PROVIDER_BAD_REQUEST` | Ошибка Кинопоиска или неверный ключ |
| 503  | `MOVIE_PROVIDER_RATE_LIMIT` | Исчерпан лимит запросов к Кинопоиску |

## Аутентификация

1. Зарегистрируйтесь: `POST /api/v1/auth/register`.
2. Войдите: `POST /api/v1/auth/login` → в ответе `token`.
3. Передавайте токен в заголовке каждого защищённого запроса:

```http
Authorization: Bearer <token>
```

Токен живёт `JWT_TTL` (по умолчанию 24 часа). На `/auth/*` действует отдельный лимит — 10 запросов в минуту с IP.

В примерах ниже:

```bash
API=http://localhost:8080
TOKEN=<token из /auth/login>
```

---

## Эндпоинты

| Метод  | Путь                                 | Auth | Описание |
| ------ | ------------------------------------ | :--: | -------- |
| GET    | `/health`                            |      | Проверка работоспособности |
| GET    | `/api/v1/movies/search`              |      | Поиск и каталог фильмов |
| GET    | `/api/v1/movies/:id`                 |      | Карточка фильма |
| GET    | `/api/v1/movies/:id/player`          |      | Ссылка на плеер |
| GET    | `/api/v1/movies/:id/comments`        |      | Комментарии к фильму |
| POST   | `/api/v1/movies/:id/comments`        |  ✅  | Добавить комментарий |
| PATCH  | `/api/v1/comments/:id`               |  ✅  | Изменить свой комментарий |
| DELETE | `/api/v1/comments/:id`               |  ✅  | Удалить свой комментарий |
| POST   | `/api/v1/auth/register`              |      | Регистрация |
| POST   | `/api/v1/auth/login`                 |      | Вход |
| GET    | `/api/v1/users/:id`                  |      | Публичный профиль |
| GET    | `/api/v1/me`                         |  ✅  | Мой профиль |
| PATCH  | `/api/v1/me`                         |  ✅  | Сменить отображаемое имя |
| PUT    | `/api/v1/me/password`                |  ✅  | Сменить пароль |
| POST   | `/api/v1/me/delete`                  |  ✅  | Удалить аккаунт |
| GET    | `/api/v1/me/favorites`               |  ✅  | Список избранного |
| PUT    | `/api/v1/me/favorites/:artid`        |  ✅  | Добавить в избранное |
| DELETE | `/api/v1/me/favorites/:artid`        |  ✅  | Убрать из избранного |
| GET    | `/api/v1/me/marks`                   |  ✅  | Мои оценки |
| PUT    | `/api/v1/me/marks/:artid`            |  ✅  | Поставить/изменить оценку |
| DELETE | `/api/v1/me/marks/:artid`            |  ✅  | Удалить оценку |
| GET    | `/api/v1/me/friends`                 |  ✅  | Мои друзья |
| POST   | `/api/v1/me/friends`                 |  ✅  | Добавить друга |
| DELETE | `/api/v1/me/friends/:id`             |  ✅  | Удалить друга |

`:id` и `:artid` у фильмов — **ID Кинопоиска** (например, `258687` — «Интерстеллар»).

Списки поддерживают пагинацию `?page=1&limit=20` (`page` ≥ 1, `limit` 1–100, по умолчанию 20).

### Служебные

#### `GET /health`

```bash
curl $API/health
```

```json
{ "data": { "status": "ok" }, "request_id": "..." }
```

### Фильмы

#### `GET /api/v1/movies/search` — поиск и каталог

Без параметров возвращает каталог (первая страница).

| Параметр      | Тип     | Описание |
| ------------- | ------- | -------- |
| `query`       | string  | Поиск по названию |
| `page`        | int     | Номер страницы, с 1 (по умолчанию 1) |
| `limit`       | int     | Размер страницы, 1–50 (по умолчанию 20) |
| `year_from`   | int     | Год выпуска от |
| `year_to`     | int     | Год выпуска до (не меньше `year_from`) |
| `rating_from` | float   | Рейтинг Кинопоиска от (0–10) |
| `rating_to`   | float   | Рейтинг Кинопоиска до (0–10) |
| `genre`       | string  | Жанр, можно повторять: `genre=драма&genre=триллер` (до 20) |
| `country`     | string  | Страна, можно повторять: `country=США&country=Великобритания` (до 20) |
| `type`        | string  | `movie`, `tv-series`, `cartoon`, `animated-series`, `anime` |
| `sort`        | string  | `rating_desc`, `rating_asc`, `year_desc`, `year_asc`, `votes_desc` |

> ℹ️ Если задан `query`, Кинопоиск ищет только по названию, и остальные фильтры могут не применяться.

Примеры:

```bash
# Поиск по названию (кириллицу кодирует --data-urlencode)
curl -G "$API/api/v1/movies/search" --data-urlencode "query=Интерстеллар"

# Каталог: лучшие драмы и триллеры США 2010–2020 с рейтингом от 7
curl -G "$API/api/v1/movies/search" \
  --data-urlencode "genre=драма" --data-urlencode "genre=триллер" \
  --data-urlencode "country=США" \
  -d year_from=2010 -d year_to=2020 -d rating_from=7 \
  -d type=movie -d sort=rating_desc -d page=1 -d limit=20

# Вторая страница аниме по году
curl "$API/api/v1/movies/search?type=anime&sort=year_desc&page=2&limit=10"
```

Ответ `200`:

```json
{
  "data": {
    "docs": [
      {
        "id": 258687,
        "name": "Интерстеллар",
        "alternative_name": "Interstellar",
        "year": 2014,
        "description": "Когда засуха, пыльные бури и вымирание растений...",
        "short_description": "Фантастический эпос про задыхающуюся Землю...",
        "type": "movie",
        "is_series": false,
        "movie_length": 169,
        "age_rating": 16,
        "rating": { "kp": 8.7, "imdb": 8.7, "tmdb": 8.4, "film": 0, "russian": 0 },
        "votes": { "kp": 1000000, "imdb": 2300000, "tmdb": 37000 },
        "poster": { "url": "https://...", "preview_url": "https://..." },
        "backdrop": { "url": "https://...", "preview_url": "https://..." },
        "genres": [{ "name": "фантастика" }, { "name": "драма" }],
        "countries": [{ "name": "США" }, { "name": "Великобритания" }]
      }
    ],
    "total": 1,
    "page": 1,
    "limit": 20,
    "total_pages": 1
  },
  "request_id": "..."
}
```

Пустые поля (`year`, `poster`, `description`…) могут отсутствовать — проверяйте их на фронте.

#### `GET /api/v1/movies/:id` — карточка фильма

```bash
curl $API/api/v1/movies/258687
```

Ответ `200` — объект фильма (как элемент `docs` выше) плюс список `persons`:

```json
{
  "data": {
    "id": 258687,
    "name": "Интерстеллар",
    "series_length": 0,
    "total_series_length": 0,
    "persons": [
      {
        "id": 797,
        "name": "Мэттью Макконахи",
        "en_name": "Matthew McConaughey",
        "photo": "https://...",
        "profession": ["актеры"]
      }
    ]
  },
  "request_id": "..."
}
```

Ошибки: `400 INVALID_MOVIE_ID`, `404 MOVIE_NOT_FOUND`, `502 MOVIE_PROVIDER_*`.

#### `GET /api/v1/movies/:id/player` — ссылка на плеер

```bash
curl $API/api/v1/movies/258687/player
```

```json
{
  "data": {
    "movie_id": 258687,
    "player_url": "https://kinodivbox.github.io/iframe?id=258687"
  },
  "request_id": "..."
}
```

Встраивание на фронте:

```html
<iframe src="https://kinodivbox.github.io/iframe?id=258687"
        width="100%" height="600" frameborder="0" allowfullscreen loading="lazy"></iframe>
```

Не забудьте разрешить домен плеера в CSP: `frame-src https://kinodivbox.github.io`.

### Аккаунт

#### `POST /api/v1/auth/register` — регистрация

| Поле           | Ограничения |
| -------------- | ----------- |
| `username`     | 3–32 символа: латиница, цифры, `_`; регистр не важен |
| `password`     | от 8 символов, не больше 72 байт |
| `display_name` | 1–50 символов, отображаемое имя |

```bash
curl -X POST $API/api/v1/auth/register \
  -H "Content-Type: application/json" \
  -d '{"username":"neo","password":"follow-the-white-rabbit","display_name":"Нео"}'
```

```json
{ "data": { "id": 1 }, "request_id": "..." }
```

`201` — создан, `409 ALREADY_EXISTS` — логин занят, `400 INVALID_INPUT` — не прошла валидация.
Лишние поля в JSON запрещены (`400 INVALID_JSON`).

#### `POST /api/v1/auth/login` — вход

```bash
curl -X POST $API/api/v1/auth/login \
  -H "Content-Type: application/json" \
  -d '{"username":"neo","password":"follow-the-white-rabbit"}'
```

```json
{
  "data": {
    "token": "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9...",
    "user": { "id": 1, "display_name": "Нео", "profile_pic": "" }
  },
  "request_id": "..."
}
```

`401 INVALID_CREDENTIALS` — неверный логин или пароль (API не сообщает, что именно).

#### `GET /api/v1/users/:id` — публичный профиль

```bash
curl $API/api/v1/users/1
```

```json
{ "data": { "id": 1, "display_name": "Нео", "profile_pic": "" }, "request_id": "..." }
```

### Профиль текущего пользователя

#### `GET /api/v1/me`

```bash
curl $API/api/v1/me -H "Authorization: Bearer $TOKEN"
```

```json
{ "data": { "id": 1, "display_name": "Нео", "profile_pic": "" }, "request_id": "..." }
```

#### `PATCH /api/v1/me` — сменить имя

```bash
curl -X PATCH $API/api/v1/me -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" -d '{"display_name":"Томас Андерсон"}'
```

`204 No Content`.

#### `PUT /api/v1/me/password` — сменить пароль

```bash
curl -X PUT $API/api/v1/me/password -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"old_password":"follow-the-white-rabbit","new_password":"there-is-no-spoon"}'
```

`204 No Content`; `401 INVALID_CREDENTIALS`, если старый пароль неверен.

#### `POST /api/v1/me/delete` — удалить аккаунт

Используется `POST`, потому что прокси часто вырезают тело у `DELETE`.

```bash
curl -X POST $API/api/v1/me/delete -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" -d '{"password":"there-is-no-spoon"}'
```

`204 No Content`. Удаление необратимо, вместе с аккаунтом удаляются его данные.

### Избранное

#### `GET /api/v1/me/favorites`

Возвращает **массив ID фильмов** — названия и постеры запрашивайте через `GET /api/v1/movies/:id`.

```bash
curl "$API/api/v1/me/favorites?page=1&limit=50" -H "Authorization: Bearer $TOKEN"
```

```json
{ "data": [535341, 258687], "request_id": "..." }
```

#### `PUT /api/v1/me/favorites/:artid` — добавить (идемпотентно)

```bash
curl -X PUT $API/api/v1/me/favorites/258687 -H "Authorization: Bearer $TOKEN"
```

#### `DELETE /api/v1/me/favorites/:artid` — убрать

```bash
curl -X DELETE $API/api/v1/me/favorites/258687 -H "Authorization: Bearer $TOKEN"
```

Оба возвращают `204 No Content`; `404 NOT_FOUND` при удалении того, чего нет.

### Оценки

#### `GET /api/v1/me/marks`

```bash
curl "$API/api/v1/me/marks?page=1&limit=50" -H "Authorization: Bearer $TOKEN"
```

```json
{ "data": [{ "art_id": 258687, "mark": 9 }], "request_id": "..." }
```

#### `PUT /api/v1/me/marks/:artid` — поставить или изменить (1–10)

```bash
curl -X PUT $API/api/v1/me/marks/258687 -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" -d '{"mark":9}'
```

#### `DELETE /api/v1/me/marks/:artid`

```bash
curl -X DELETE $API/api/v1/me/marks/258687 -H "Authorization: Bearer $TOKEN"
```

Оба возвращают `204 No Content`.

### Друзья

#### `GET /api/v1/me/friends`

```bash
curl "$API/api/v1/me/friends?page=1&limit=50" -H "Authorization: Bearer $TOKEN"
```

```json
{ "data": [{ "id": 2, "display_name": "Тринити", "profile_pic": "" }], "request_id": "..." }
```

#### `POST /api/v1/me/friends` — добавить

```bash
curl -X POST $API/api/v1/me/friends -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" -d '{"user_id":2}'
```

`201 Created`; `409 ALREADY_EXISTS` — уже в друзьях; `400` — нельзя добавить себя; `404` — нет такого пользователя.

#### `DELETE /api/v1/me/friends/:id`

```bash
curl -X DELETE $API/api/v1/me/friends/2 -H "Authorization: Bearer $TOKEN"
```

`204 No Content`.

### Комментарии

#### `GET /api/v1/movies/:id/comments` — публично

```bash
curl "$API/api/v1/movies/258687/comments?page=1&limit=50"
```

```json
{
  "data": [
    { "id": 3, "user_id": 1, "author_name": "Нео", "text": "Лучший фильм Нолана" }
  ],
  "request_id": "..."
}
```

#### `POST /api/v1/movies/:id/comments` — добавить (1–300 символов)

```bash
curl -X POST $API/api/v1/movies/258687/comments -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" -d '{"text":"Лучший фильм Нолана"}'
```

```json
{ "data": { "id": 3 }, "request_id": "..." }
```

#### `PATCH /api/v1/comments/:id` — изменить свой

```bash
curl -X PATCH $API/api/v1/comments/3 -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" -d '{"text":"Пересмотрел — всё ещё лучший"}'
```

#### `DELETE /api/v1/comments/:id` — удалить свой

```bash
curl -X DELETE $API/api/v1/comments/3 -H "Authorization: Bearer $TOKEN"
```

Оба возвращают `204 No Content`; чужой комментарий — `404 NOT_FOUND`.

## Ограничения и валидация

| Что                         | Ограничение |
| --------------------------- | ----------- |
| Тело запроса                | до 1 МиБ, только известные поля JSON |
| Логин                       | `^[a-z0-9_]{3,32}$` (приводится к нижнему регистру) |
| Пароль                      | 8+ символов, ≤ 72 байт (ограничение bcrypt) |
| Отображаемое имя            | 1–50 символов |
| Комментарий                 | 1–300 символов |
| Оценка                      | целое 1–10 |
| Пагинация списков           | `limit` ≤ 100 |
| Пагинация поиска            | `limit` ≤ 50 |
| Rate limit (общий)          | `RATE_LIMIT_REQUESTS` за `RATE_LIMIT_WINDOW` с IP |
| Rate limit (`/auth/*`)      | 10 запросов в минуту с IP |

## Тесты

```bash
go test ./...                                   # все тесты
go test -race -cover ./...                      # с детектором гонок и покрытием
go test -coverprofile=coverage.out ./... && go tool cover -html=coverage.out
```

Тесты не требуют БД, Redis или ключа Кинопоиска: внешние зависимости заменены моками и `httptest`.

## CI/CD и релизы

| Workflow | Когда | Что делает |
| -------- | ----- | ---------- |
| [`ci.yml`](.github/workflows/ci.yml) | push в любую ветку кроме `main`, pull request в `main` | `gofmt`, `go vet`, сборка, тесты с `-race` и покрытием |
| [`release.yml`](.github/workflows/release.yml) | push в `main`, ручной запуск | прогоняет `ci.yml`, отправляет покрытие в Qlty, собирает Docker-образ, сохраняет его в `treviewer-api-v1.0.N.tar` и публикует GitHub Release с тегом `v1.0.N` |

Если тесты падают, релиз не создаётся.

### Бейджи качества кода и покрытия (Qlty)

Code Climate Quality в 2025 году переехал в [Qlty](https://qlty.sh). Чтобы заработали бейджи
Maintainability и Coverage:

1. Войдите на [qlty.sh](https://qlty.sh) через GitHub и добавьте репозиторий (установите Qlty GitHub App).
2. Покрытие отправляется через OIDC — секреты не нужны. Если OIDC недоступен, создайте в Qlty
   Coverage Token и добавьте его в **Settings → Secrets → Actions** как `QLTY_COVERAGE_TOKEN`,
   а в `ci.yml` замените `oidc: true` на `token: ${{ secrets.QLTY_COVERAGE_TOKEN }}`.
3. Для приватного репозитория бейджи видны только участникам с доступом в Qlty.

## Структура проекта

```text
cmd/server/            точка входа: конфиг, зависимости, HTTP-сервер, graceful shutdown
internal/
  auth/                выпуск и проверка JWT
  cache/               Redis и кэш фильмов
  client/              подключение к PostgreSQL; kinopoisk/ — HTTP-клиент poiskkino.dev
  config/              чтение переменных окружения
  handler/             HTTP-обработчики и разбор параметров
  middleware/          CORS, auth, rate limit, request id, логирование, security headers
  model/               модели фильмов и плеера
  repository/          SQL-запросы
  response/            единый формат ответов
  router/              маршруты
  service/             бизнес-логика, валидация, миграции
.env.example           шаблон настроек
docker-compose.example.yml  пример запуска с PostgreSQL и Redis
Dockerfile             многоэтапная сборка образа
```

## Частые проблемы

| Симптом | Причина и решение |
| ------- | ----------------- |
| `500` на поиске, в логах `context deadline exceeded` к `api.kinopoisk.dev` | Сервис переехал. Поставьте `KINOPOISK_BASE_URL=https://api.poiskkino.dev`. |
| `502 MOVIE_PROVIDER_AUTH_ERROR` | Неверный или просроченный `KINOPOISK_API_KEY`. |
| `503 MOVIE_PROVIDER_RATE_LIMIT` | Исчерпан дневной лимит ключа Кинопоиска. |
| API не стартует: `jwt secret must be at least 32 bytes` | Задайте `JWT_SECRET` длиной от 32 байт. |
| API не стартует: `username hash key must be at least 16 bytes` | Задайте `USERNAME_HASH_KEY`. |
| Контейнер не видит БД/Redis на хосте | `--add-host=host.docker.internal:host-gateway` и `DATABASE_URL=host.docker.internal`. |
| В браузере `blocked:mixed-content` | Страница по HTTPS, а API по HTTP. Проксируйте `/api` через тот же домен. |
| В браузере ошибка CORS | Добавьте origin фронта в `CORS_ALLOWED_ORIGINS` точно: со схемой, без `/` в конце. |
| Все пользователи упираются в rate limit | За прокси все запросы приходят с одного IP — настройте доверенные прокси / `X-Forwarded-For`. |
