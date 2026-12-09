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
- Подробная карточка фильма: описание, рейтинги, постер, жанры, страны, актёры и необязательная палитра цветов, вычисленная из постера.
- Ссылка на онлайн-плеер kinodivbox для любого фильма по ID Кинопоиска.
- Регистрация и вход по логину и паролю (bcrypt + JWT в HttpOnly-куке на 30 дней).
- Профили с аватаром, обложкой, любимым фильмом и тегами к фильмам; необязательная палитра цветов из обложки; поиск людей.
- Расширенные отзывы: семь критериев, рекомендация и текст; итоговая оценка — среднее.
- Личные сообщения со сквозным шифрованием и настройкой «кто может писать».
- Избранное, друзья, комментарии с ветками ответов.
- Анти-спам по пользователю: лимиты на сообщения, правки, комментарии и загрузки.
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
| Go         | 1.26.11+          | сборка и запуск без Docker                   |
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
| `JWT_TTL`               | `720h`                               |                    | Срок жизни сессии и токена (`24h`, `168h`, `720h`…). |
| `COOKIE_SECURE`         | `true`                               |                    | Флаг `Secure` у куки сессии. Для временного HTTP-деплоя требуется явное `false`. |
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

## Деплой на сервер

### Публикация и обновление

После успешных тестов workflow `Release` собирает один образ `linux/amd64`, прикрепляет его
как `.tar` к GitHub Release и публикует тот же образ в `trevoga/treviewer-api` с тегом
`v1.0.N`. Тег `latest` обновляет только запуск для актуального коммита `main`.

Для публикации создайте [токен Docker Hub](https://app.docker.com/settings/personal-access-tokens)
с правами **Read & Write** и сохраните его в GitHub через [Settings → Secrets and variables → Actions](https://github.com/trevooga/treviewerAPI/settings/secrets/actions)
как секрет репозитория `DOCKERHUB_TOKEN`. После этого запустите [Release](https://github.com/trevooga/treviewerAPI/actions/workflows/release.yml)
вручную для `main` или сделайте следующий push в `main`. При пустом секрете workflow
публикует GitHub Release и пишет предупреждение о пропуске публикации в Docker Hub.

На сервере системный таймер проверяет `latest` раз в минуту. При изменении он скачивает
образ по digest, пересоздаёт сервис `cinema-api` существующего Compose-проекта и проверяет
`http://127.0.0.1:9999/health`. Успешный digest сохраняется в
`/opt/treviewer-api/docker-compose.override.yml`, который Compose подхватывает автоматически.
Если запуск или проверка не удались, скрипт возвращает предыдущий образ и пропускает
отклонённый digest при следующих проверках. При замене контейнера возможна короткая пауза в работе API.
Серверу нужен доступ к публичному Docker Hub по HTTPS. Настройки API берутся из серверного `.env`.

### Управление и откат

Команды выполняются на сервере с правами root.

```bash
treviewer-deploy status                       # выбранный образ, предыдущий образ и состояние контейнера
systemctl list-timers treviewer-deploy.timer  # следующая проверка
journalctl -u treviewer-deploy.service -n 50  # результат обновлений
systemctl start treviewer-deploy.service      # проверить наличие обновления сейчас

treviewer-deploy pause                        # приостановить автообновления
treviewer-deploy rollback                     # вернуть предыдущий образ, включая исходный локальный образ
treviewer-deploy rollback v1.0.3              # выбрать конкретный тег, если он опубликован в Docker Hub
treviewer-deploy resume                       # возобновить автообновления и разрешить повторную попытку
```

Ручной откат приостанавливает автообновления, пока вы не выполните `resume`. После
возобновления таймер снова применит текущий `latest`. Откат переключает образ API.
Для изменений схемы PostgreSQL нужен совместимый релиз или отдельный план восстановления БД.

Чтобы сменить репозиторий, задайте GitHub Actions variable `DOCKERHUB_IMAGE` в формате
`namespace/repository` и укажите то же значение в `/etc/treviewer-deploy.conf` на сервере.
Workflow берёт имя пользователя из `namespace`. Для публикации от другого пользователя
задайте переменную `DOCKERHUB_USERNAME`. Чтобы поменять интервал, выполните
`systemctl edit treviewer-deploy.timer` и задайте, например:

```ini
[Timer]
OnBootSec=
OnUnitInactiveSec=
OnBootSec=30s
OnUnitInactiveSec=3min
```

Затем выполните `systemctl restart treviewer-deploy.timer`.

### Установка на сервере

Для установки рядом с существующим `docker-compose.yml` нужны Docker Compose, `curl`,
`jq`, `flock` и systemd. Скопируйте каталог [`deploy/`](deploy/) на сервер и выполните
из корня скопированного проекта от root:

```bash
install -m 0755 deploy/treviewer-deploy /usr/local/sbin/treviewer-deploy
test -e /etc/treviewer-deploy.conf || install -m 0644 deploy/treviewer-deploy.conf /etc/treviewer-deploy.conf
install -m 0644 deploy/treviewer-deploy.{service,timer} /etc/systemd/system/
systemctl daemon-reload
systemctl enable --now treviewer-deploy.timer
```

В `/etc/treviewer-deploy.conf` задаются путь к Compose-проекту, имя сервиса и адрес `/health`.

Рекомендуемая схема: фронтенд и API на **одном домене**, reverse proxy отдаёт статику и проксирует `/api/`
и `/health` на контейнер. Так не нужен CORS и нет проблем с mixed content (HTTPS-страница → HTTP-API).

### Apache

```bash
a2enmod proxy proxy_http headers rewrite setenvif ssl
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
    SetEnvIf Request_URI "^/api/v1/me/events$" no-gzip=1
    ProxyPass        /api/v1/me/events http://127.0.0.1:9999/api/v1/me/events timeout=75
    ProxyPassReverse /api/v1/me/events http://127.0.0.1:9999/api/v1/me/events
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

    location = /api/v1/me/events {
        proxy_pass http://127.0.0.1:9999;
        proxy_http_version 1.1;
        proxy_set_header Connection "";
        proxy_set_header Host $http_host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
        proxy_buffering off;
        proxy_cache off;
        proxy_read_timeout 75s;
        gzip off;
    }

    location /api/ {
        proxy_pass http://127.0.0.1:9999;
        proxy_set_header Host $http_host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
    }

    location = /health { proxy_pass http://127.0.0.1:9999; }
}
```

## Формат ответов и ошибок

Успешные JSON-ответы обёрнуты в `data`:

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
2. Войдите: `POST /api/v1/auth/login`. Сервер ставит **HttpOnly-куку** `treviewer_session` на `JWT_TTL` (по умолчанию 30 дней) и возвращает тот же `token` в теле.
3. Дальше подходит любой способ:
   - **браузер** — кука отправляется сама. Изменяющие запросы (`POST`, `PUT`, `PATCH`, `DELETE`) с кукой должны нести заголовок `X-Requested-With: treviewer` — это защита от CSRF;
   - **скрипты и приложения** — заголовок `Authorization: Bearer <token>`.
4. Выход: `POST /api/v1/auth/logout` удаляет куку.

Кука `SameSite=Strict`, `HttpOnly`, `Secure` (если `COOKIE_SECURE=true`): JavaScript страницы её не видит, а другие сайты не могут отправить её вместе со своими запросами. На `/auth/*` действует отдельный лимит — 10 запросов в минуту с IP.

Браузер отклоняет `Secure`-куку, выданную по HTTP на публичном домене. Вход может вернуть `200`, а следующий `GET /api/v1/me` — `401`. Для временного HTTP-деплоя задайте `COOKIE_SECURE=false` в `.env`, который читает API, и перезапустите процесс. При запуске через Compose с `env_file` пересоздайте только контейнер API командой `docker compose up -d --no-deps --force-recreate api`, чтобы контейнер получил новое окружение. Для HTTPS верните `COOKIE_SECURE=true`, в том числе если reverse proxy принимает HTTPS и обращается к API по HTTP.

На HTTP пароль, JWT и данные запросов передаются открытым текстом. `HttpOnly` ограничивает доступ к куке из JavaScript, а `SameSite=Strict` и `X-Requested-With: treviewer` защищают браузерные запросы с кукой от CSRF. Для шифрования личных сообщений браузеру нужен защищённый контекст Web Crypto, поэтому на обычном HTTP-домене вход может работать, а переписка останется недоступной.

В примерах ниже:

```bash
API=http://localhost:8080
# вход с сохранением куки в cookies.txt
curl -c cookies.txt -X POST $API/api/v1/auth/login -H "Content-Type: application/json" \
  -d '{"username":"neo","password":"follow-the-white-rabbit"}'
TOKEN=<token из ответа>   # для примеров с Authorization: Bearer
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
| POST   | `/api/v1/auth/login`                 |      | Вход (ставит куку сессии) |
| POST   | `/api/v1/auth/logout`                |      | Выход (удаляет куку) |
| GET    | `/api/v1/users/:id`                  |      | Публичный профиль |
| GET    | `/api/v1/users/search?q=`            |  ✅  | Поиск людей |
| GET    | `/api/v1/users/:id/avatar`, `/banner`|      | Аватар и обложка |
| GET    | `/api/v1/users/:id/reviews`          |      | Отзывы пользователя |
| GET    | `/api/v1/users/:id/tags`             |      | Теги пользователя |
| GET    | `/api/v1/users/:id/public-key`       |  ✅  | Публичный ключ для шифрования |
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
| PATCH  | `/api/v1/me/settings`                |  ✅  | Кто может писать, любимый фильм |
| PUT/DELETE | `/api/v1/me/media/:kind`         |  ✅  | Аватар (`avatar`) и обложка (`banner`) |
| GET/PUT | `/api/v1/me/keys`                   |  ✅  | Ключи шифрования сообщений |
| GET/PUT/DELETE | `/api/v1/me/reviews[/:artid]` |  ✅  | Расширенные отзывы |
| PUT/DELETE | `/api/v1/me/tags/:artid`         |  ✅  | Теги к фильмам |
| GET    | `/api/v1/me/conversations`           |  ✅  | Диалоги |
| GET/POST | `/api/v1/me/conversations/:id/messages` | ✅ | Сообщения диалога / отправить |
| POST   | `/api/v1/me/conversations/:id/read`  |  ✅  | Прочитать диалог |
| PATCH/DELETE | `/api/v1/me/messages/:id`      |  ✅  | Изменить / удалить своё сообщение |
| GET    | `/api/v1/me/messages/updates?since=` |  ✅  | Изменения для опроса |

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

Ответ `200` — объект фильма (как элемент `docs` выше) плюс список `persons`
и необязательный объект `palette`:

```json
{
  "data": {
    "id": 258687,
    "name": "Интерстеллар",
    "series_length": 0,
    "total_series_length": 0,
    "poster": { "url": "https://...", "preview_url": "https://..." },
    "persons": [
      {
        "id": 797,
        "name": "Мэттью Макконахи",
        "en_name": "Matthew McConaughey",
        "photo": "https://...",
        "profession": ["актеры"]
      }
    ],
    "palette": {
      "background": "#0e1116",
      "surface": "#1a2028",
      "accent": "#e6b422",
      "text": "#f4f6fa"
    }
  },
  "request_id": "..."
}
```

Поле `palette` необязательное, но стабильное по форме, когда присутствует. Оно
возвращается только в карточке фильма (`GET /api/v1/movies/:id`) и содержит
четыре цвета, каждый в строгом формате `#RRGGBB` (сервер нормализует и проверяет
значения):

| Ключ | Назначение |
| ---- | ---------- |
| `background` | Основной фон страницы фильма |
| `surface` | Фон карточек и панелей поверх фона |
| `accent` | Акцентный цвет ссылок, кнопок и активных элементов |
| `text` | Основной цвет текста с контрастом к фону |

Палитра вычисляется из постера, уже полученного от доверенного провайдера, и
кэшируется вместе с фильмом в Redis, поэтому повторные запросы не скачивают и не
обрабатывают постер заново. Если постер отсутствует, недоступен или не может быть
безопасно обработан, API возвращает нейтральную читаемую палитру. Старые клиенты
могут игнорировать `palette` — остальной JSON не меняется, так что ответ обратно
совместим. Записи в Redis, созданные до появления палитры, могут не содержать это
поле до истечения `MOVIE_CACHE_TTL` и повторного обогащения.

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

### Профиль текущего пользователя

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
    { "id": 3, "user_id": 1, "author_name": "Нео", "text": "Лучший фильм Нолана", "parent_id": 0, "created_at": "2026-10-26T02:20:00Z" },
    { "id": 4, "user_id": 2, "author_name": "Тринити", "text": "Согласна", "parent_id": 3, "created_at": "2026-10-26T02:21:00Z" }
  ],
  "request_id": "..."
}
```

`parent_id` = 0 — корневой комментарий, иначе id корня ветки.

#### `POST /api/v1/movies/:id/comments` — добавить (1–300 символов)

Чтобы ответить в ветке, передайте `parent_id` любого комментария этой ветки — ответ привяжется к её корню.

```bash
curl -X POST $API/api/v1/movies/258687/comments -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" -d '{"text":"Лучший фильм Нолана"}'

# ответ в ветке
curl -X POST $API/api/v1/movies/258687/comments -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" -d '{"text":"Согласна","parent_id":3}'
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

### Профили и настройки

#### `GET /api/v1/users/:id` — публичный профиль

Гость получает публичные поля. Вошедший пользователь — ещё `can_message` (можно ли ему писать этому человеку) и `is_friend` (добавил ли он его в друзья).

```bash
curl $API/api/v1/users/1
```

```json
{
  "data": {
    "id": 1,
    "display_name": "Нео",
    "avatar_url": "/api/v1/users/1/avatar?v=1792970000",
    "banner_url": "/api/v1/users/1/banner?v=1792970000",
    "banner_palette": {
      "background": "#0e1116",
      "surface": "#1a2028",
      "accent": "#e6b422",
      "text": "#f4f6fa"
    },
    "favorite_movie_id": 258687,
    "can_message": true,
    "is_friend": false,
    "has_keys": true
  },
  "request_id": "..."
}
```

`avatar_url` и `banner_url` пустые, если картинка не загружена. `has_keys` — включены ли у человека сообщения (он хотя бы раз входил после обновления).

Поле `banner_palette` необязательное. Оно появляется в ответах `GET /api/v1/users/:id`
и `GET /api/v1/me`, когда у профиля есть сохранённая обложка (`banner_url` не пустой)
и сервер смог безопасно декодировать её байты. Формат совпадает с `palette` фильма:
четыре цвета, каждый в строгом `#RRGGBB`.

| Ключ | Назначение |
| ---- | ---------- |
| `background` | Основной фон страницы профиля |
| `surface` | Фон карточек и панелей поверх фона |
| `accent` | Акцентный цвет ссылок, кнопок и активных элементов |
| `text` | Основной цвет текста с контрастом к фону |

Палитра вычисляется только из уже сохранённых на сервере байтов обложки; произвольные
URL не запрашиваются, существующие права доступа к медиа и приватность не меняются.
Уже загруженные обложки работают без повторной загрузки — цвета вычисляются из текущей
картинки при формировании ответа. Декодирование использует тот же ограниченный декодер
и проверку контраста, что и палитра постера фильма; новые столбцы и миграции не нужны.
Если обложки нет, она недоступна, повреждена или не проходит действующие ограничения
по размеру файла и размерам изображения, поле `banner_palette` отсутствует, а профиль
отдаётся в обычном тёмном оформлении. Поле дополняет ответ и обратно совместимо:
`banner_url` и остальные поля не меняются, а старые клиенты могут игнорировать
`banner_palette`.

#### `GET /api/v1/users/search?q=нео` — поиск людей (нужен вход)

Ищет по части отображаемого имени (2–50 символов) и по точному логину. До 20 результатов.

```json
{ "data": [{ "id": 1, "display_name": "Нео", "avatar_url": "" }], "request_id": "..." }
```

#### `GET /api/v1/me` — мой профиль

Как публичный профиль (включая необязательный `banner_palette`), плюс `message_policy`.

#### `PATCH /api/v1/me/settings` — кто может писать и любимый фильм

```bash
curl -X PATCH $API/api/v1/me/settings -b cookies.txt -H "X-Requested-With: treviewer" \
  -H "Content-Type: application/json" -d '{"message_policy":"friends","favorite_movie_id":258687}'
```

`message_policy`: `all` — все, `friends` — только те, кого вы добавили в друзья, `nobody` — никто. `favorite_movie_id: 0` убирает любимый фильм.

#### Аватар и обложка

| Метод | Путь | Описание |
| ----- | ---- | -------- |
| PUT | `/api/v1/me/media/avatar` | Загрузить аватар (тело — JPEG или PNG до 5 МиБ) |
| PUT | `/api/v1/me/media/banner` | Загрузить обложку профиля |
| DELETE | `/api/v1/me/media/:kind` | Убрать картинку |
| GET | `/api/v1/users/:id/avatar` | Аватар (JPEG, публично) |
| GET | `/api/v1/users/:id/banner` | Обложка (JPEG, публично) |

```bash
curl -X PUT $API/api/v1/me/media/avatar -b cookies.txt -H "X-Requested-With: treviewer" \
  -H "Content-Type: image/jpeg" --data-binary @photo.jpg
```

Сервер проверяет размеры до декодирования (16–4096 px), вырезает центр нужных пропорций, уменьшает аватар до **256×256**, обложку до **1500×500** и перекодирует в JPEG. Перекодирование убирает EXIF и любые вложенные данные. Фронтенд дополнительно уменьшает картинку в браузере, поэтому на сервер уходит несколько десятков КБ.

### Расширенные отзывы

Оценка фильма складывается из семи критериев 1–10. Итог `overall` — среднее, округлённое до десятых (считает БД).

| Поле | Критерий |
| ---- | -------- |
| `atmosphere` | Атмосфера |
| `sound` | Звук и музыка |
| `acting` | Игра актёров |
| `graphics` | Графика |
| `sets` | Декорации |
| `plot` | Сюжет |
| `complexity` | Сложность сюжета |
| `recommend` | Рекомендует ли фильм (`true`/`false`) |
| `text` | Текст отзыва, до 2000 символов (необязательно) |

| Метод | Путь | Описание |
| ----- | ---- | -------- |
| PUT | `/api/v1/me/reviews/:artid` | Поставить или изменить отзыв |
| GET | `/api/v1/me/reviews/:artid` | Мой отзыв на фильм (404 — нет) |
| GET | `/api/v1/me/reviews` | Мои отзывы |
| DELETE | `/api/v1/me/reviews/:artid` | Удалить отзыв |
| GET | `/api/v1/users/:id/reviews` | Отзывы пользователя (публично) |

```bash
curl -X PUT $API/api/v1/me/reviews/258687 -b cookies.txt -H "X-Requested-With: treviewer" \
  -H "Content-Type: application/json" \
  -d '{"atmosphere":10,"sound":10,"acting":9,"graphics":9,"sets":8,"plot":9,"complexity":8,"recommend":true,"text":"Саундтрек — отдельный персонаж"}'
```

```json
{
  "data": {
    "art_id": 258687, "atmosphere": 10, "sound": 10, "acting": 9, "graphics": 9,
    "sets": 8, "plot": 9, "complexity": 8, "recommend": true,
    "text": "Саундтрек — отдельный персонаж", "overall": 9, "updated_at": "2026-10-26T02:30:00Z"
  },
  "request_id": "..."
}
```

### Теги к фильмам

Подпись, которая показывается над постером фильма в профиле. Текст до 24 символов, цвет `#RRGGBB`, стили `bold`, `glow` (свечение), `pixel` (пиксельный «майнкрафт» шрифт), `underline`.

| Метод | Путь | Описание |
| ----- | ---- | -------- |
| PUT | `/api/v1/me/tags/:artid` | Поставить или изменить тег |
| DELETE | `/api/v1/me/tags/:artid` | Убрать тег |
| GET | `/api/v1/users/:id/tags` | Теги пользователя (публично) |

```bash
curl -X PUT $API/api/v1/me/tags/326 -b cookies.txt -H "X-Requested-With: treviewer" \
  -H "Content-Type: application/json" \
  -d '{"text":"Самая лютая шляпа","color":"#e5484d","bold":true,"glow":false,"pixel":false,"underline":false}'
```

### Личные сообщения (сквозное шифрование)

Сервер хранит и пересылает **только шифротекст**. Расшифровать сообщения могут лишь собеседники.

**Как это устроено**

1. При первом входе браузер создаёт пару ключей ECDH P-256. Закрытый ключ шифруется ключом, выведенным из пароля (PBKDF2-SHA256, 600 000 итераций → AES-GCM), и только в таком виде отправляется на сервер (`PUT /me/keys`). В браузере закрытый ключ хранится в IndexedDB как неизвлекаемый `CryptoKey`.
2. Ключ диалога = HKDF-SHA256(ECDH(мой закрытый, его публичный)) — одинаковый у обоих собеседников.
3. Каждое сообщение шифруется AES-256-GCM со случайным IV. В дополнительные данные (AAD) записаны id отправителя и получателя: сервер не может выдать сообщение за чужое.
4. На новом устройстве закрытый ключ скачивается (`GET /me/keys`) и открывается паролем. При смене пароля клиент перешифровывает его новым паролем.

| Метод | Путь | Описание |
| ----- | ---- | -------- |
| GET / PUT | `/api/v1/me/keys` | Мой публичный и зашифрованный закрытый ключ |
| GET | `/api/v1/users/:id/public-key` | Публичный ключ собеседника |
| GET | `/api/v1/me/conversations` | Диалоги: собеседник, последнее сообщение, непрочитанные |
| GET | `/api/v1/me/conversations/:id/messages?before=` | Сообщения диалога (по 50, от новых к старым) |
| POST | `/api/v1/me/conversations/:id/messages` | Отправить `{ciphertext, iv}` |
| POST | `/api/v1/me/conversations/:id/read` | Отметить входящие прочитанными |
| PATCH | `/api/v1/me/messages/:id` | Изменить своё сообщение (новый шифротекст) |
| DELETE | `/api/v1/me/messages/:id` | Удалить своё сообщение у обоих |
| GET | `/api/v1/me/events` | Поток Server-Sent Events для текущего пользователя |
| GET | `/api/v1/me/messages/updates?since=&after_id=` | До 200 изменений после курсора `(updated_at, id)`. Без `after_id` действует прежний фильтр `updated_at > since` |

Поток `/me/events` открывается с того же origin под действующей сессией. Сразу приходит событие
`ready`, затем `messages` после сохранения сообщения, правки, удаления или отметки о прочтении.
Данные каждого события — `{}`. Сообщения и счётчики запрашиваются через существующий API.
Клиент догоняет пропущенные изменения после `ready` и передаёт `updated_at` (RFC 3339 с полной
точностью) и `id` последнего элемента для запроса следующей страницы. При нескольких изменениях
за время одного чтения событие может быть общим.

Каждый экземпляр API держит одно отдельное PostgreSQL-соединение с `LISTEN`. При его потере
открытые потоки завершаются и браузеры подключаются снова. Поток посылает heartbeat каждые 25 секунд.
На экземпляр API доступно до 1024 потоков и до шести на пользователя.

```json
{
  "data": {
    "id": 42, "sender_id": 1, "recipient_id": 2,
    "ciphertext": "6xJwWMotO3DNGu8Q2skLg8AUSGIR9eXj…", "iv": "zGbjdUUYKxIYE1Bg",
    "created_at": "2026-10-26T02:22:00Z", "edited_at": null, "read_at": null,
    "deleted": false, "updated_at": "2026-10-26T02:22:00.123456Z"
  },
  "request_id": "..."
}
```

Внутри шифротекста — JSON `{"v":1,"text":"…"}` или `{"v":1,"text":"…","movie":{"id":258687,"name":"…","mark":9}}` для «Поделиться». Текст до 2000 символов, шифротекст до 12 КиБ.

| Код | Когда |
| --- | ----- |
| `403 MESSAGES_FORBIDDEN` | Получатель ограничил сообщения (`friends`/`nobody`) |
| `409 RECIPIENT_NO_KEYS` | Получатель ещё не входил после включения шифрования |
| `429 SPAM_LIMIT` | Превышен лимит отправки или правок (см. ниже), в заголовке `Retry-After` |

**Что видит сервер:** кто кому и когда писал, размер сообщений, отметки о прочтении. **Чего не видит:** текст, фильмы в сообщениях, уведомления (они хранятся только в браузере, зашифрованными локальным ключом).

### Анти-спам

Помимо общего лимита по IP, действия считаются по пользователю в Redis (при недоступности Redis — в памяти процесса), поэтому лимит нельзя обойти сменой IP.

| Действие | Лимиты |
| -------- | ------ |
| Отправка сообщения | 5 за 10 с, 40 в минуту, 600 в сутки |
| Новый собеседник | 15 в сутки |
| Правка или удаление сообщения, правка комментария | 10 в минуту, 60 в час |
| Комментарий | 5 в минуту, 60 в час |
| Загрузка аватара/обложки | 10 в час |
| Отзывы, теги, настройки | 30 в минуту |
| Поиск людей | 30 в минуту |
| Сохранение ключей | 10 в час |

## Ограничения и валидация

| Что                         | Ограничение |
| --------------------------- | ----------- |
| Тело запроса                | до 1 МиБ, только известные поля JSON |
| Логин                       | `^[a-z0-9_]{3,32}$` (приводится к нижнему регистру) |
| Пароль                      | 8+ символов, ≤ 72 байт (ограничение bcrypt) |
| Отображаемое имя            | 1–50 символов |
| Поиск людей                 | 2–50 символов, до 20 результатов |
| Комментарий                 | 1–300 символов |
| Оценка, критерий отзыва     | целое 1–10 |
| Отзыв                       | до 2000 символов |
| Тег                         | 1–24 символа, цвет `#RRGGBB` |
| Сообщение                   | до 2000 символов текста, шифротекст до 12 КиБ |
| Аватар / обложка            | JPEG или PNG до 5 МиБ, 16–4096 px; хранится 256×256 / 1500×500 |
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
| [`release.yml`](.github/workflows/release.yml) | push в `main`, ручной запуск для `main` | прогоняет `ci.yml`, публикует GitHub Release с `.tar` и отправляет образ в Docker Hub для [автоматического деплоя](#деплой-на-сервер) |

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
