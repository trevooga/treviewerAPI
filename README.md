# treviewerAPI

# Cinema API

Backend API для онлайн-кинотеатра.

API предоставляет:

* поиск фильмов;
* получение информации о конкретном фильме;
* получение URL видеоплеера;
* health-check сервиса.

## Base URL

Для локального запуска:

```text
http://localhost:8080
```

Для Docker на сервере:

```text
http://<SERVER_IP>:9999
```

Пример:

```text
http://82.26.171.189:9999
```

> В production рекомендуется использовать HTTPS и reverse proxy, например:
>
> ```text
> https://trevooga.ru
> ```

---

# API v1

Все основные endpoints находятся под:

```text
/api/v1
```

---

# 1. Health Check

Проверка доступности API.

### Request

```http
GET /health
```

### Example

```bash
curl http://localhost:8080/health
```

### Response

```json
{
  "status": "ok"
}
```

### HTTP Statuses

| Status | Description  |
| ------ | ------------ |
| `200`  | API работает |

---

# 2. Поиск фильмов

Основной endpoint для страницы каталога и поиска.

### Request

```http
GET /api/v1/movies/search
```

### Query Parameters

| Parameter     | Type     | Required | Description                      |
| ------------- | -------- | -------: | -------------------------------- |
| `query`       | string   |       No | Полнотекстовый поиск по названию |
| `page`        | integer  |       No | Номер страницы                   |
| `limit`       | integer  |       No | Количество фильмов на странице   |
| `year_from`   | integer  |       No | Минимальный год выпуска          |
| `year_to`     | integer  |       No | Максимальный год выпуска         |
| `rating_from` | number   |       No | Минимальный рейтинг Кинопоиска   |
| `rating_to`   | number   |       No | Максимальный рейтинг Кинопоиска  |
| `genres`      | string[] |       No | Жанры                            |
| `countries`   | string[] |       No | Страны                           |
| `type`        | string   |       No | Тип контента                     |
| `sort_field`  | string   |       No | Поле сортировки                  |
| `sort_type`   | integer  |       No | Направление сортировки           |

## Типы контента

Допустимые значения:

```text
movie
tv-series
cartoon
animated-series
anime
```

## Сортировка

`sort_type`:

```text
-1 — по убыванию
 1 — по возрастанию
```

Например:

```text
sort_field=rating.kp
sort_type=-1
```

означает:

> Сначала фильмы с самым высоким рейтингом Кинопоиска.

---

## Простой поиск

```http
GET /api/v1/movies/search?query=Интерстеллар
```

Пример:

```bash
curl "http://localhost:8080/api/v1/movies/search?query=Интерстеллар"
```

---

## Поиск с пагинацией

```http
GET /api/v1/movies/search?query=Интерстеллар&page=1&limit=20
```

Frontend должен хранить текущий номер страницы и запрашивать следующую страницу:

```text
?page=2&limit=20
?page=3&limit=20
?page=4&limit=20
```

---

## Поиск по году

```http
GET /api/v1/movies/search?year_from=2010&year_to=2020
```

---

## Поиск по рейтингу

```http
GET /api/v1/movies/search?rating_from=7&rating_to=10
```

---

## Поиск по типу

Например, только фильмы:

```http
GET /api/v1/movies/search?type=movie
```

Аниме:

```http
GET /api/v1/movies/search?type=anime
```

---

## Поиск по жанрам

Несколько жанров:

```text
genres=драма&genres=триллер
```

Пример:

```http
GET /api/v1/movies/search?genres=драма&genres=триллер
```

---

## Поиск по странам

```http
GET /api/v1/movies/search?countries=США&countries=Великобритания
```

---

## Комбинированный поиск

Пример:

```http
GET /api/v1/movies/search?query=Интерстеллар&year_from=2010&year_to=2020&rating_from=7&rating_to=10&type=movie&page=1&limit=20
```

---

# 3. Получение информации о фильме

Используется для страницы фильма.

### Request

```http
GET /api/v1/movies/:id
```

Где `id` — идентификатор фильма.

Например:

```http
GET /api/v1/movies/550
```

### Example

```bash
curl "http://localhost:8080/api/v1/movies/550"
```

### Использование на frontend

При открытии страницы:

```text
/movie/550
```

frontend делает:

```http
GET /api/v1/movies/550
```

и получает всю необходимую информацию для карточки/страницы фильма.

---

# 4. Получение видеоплеера

Endpoint возвращает URL видеоплеера для фильма.

### Request

```http
GET /api/v1/movies/:id/player
```

Например:

```http
GET /api/v1/movies/550/player
```

### Example

```bash
curl "http://localhost:8080/api/v1/movies/550/player"
```

---

# Сценарий страницы фильма

Рекомендуемый flow для frontend:

```text
Пользователь открывает фильм
        │
        ▼
GET /api/v1/movies/:id
        │
        ▼
Отображение информации о фильме
        │
        ▼
GET /api/v1/movies/:id/player
        │
        ▼
Получение URL видеоплеера
        │
        ▼
Отображение плеера
```

Например:

```text
/movie/550
```

Frontend:

```http
GET /api/v1/movies/550
```

После получения информации:

```http
GET /api/v1/movies/550/player
```

URL из ответа используется для отображения видеоплеера.

---

# Query Parameters — frontend mapping

Рекомендуемый объект фильтров:

```javascript
const filters = {
    query: "",
    page: 1,
    limit: 20,
    year_from: null,
    year_to: null,
    rating_from: null,
    rating_to: null,
    genres: [],
    countries: [],
    type: null,
    sort_field: "rating.kp",
    sort_type: -1
};
```

При формировании URL пустые значения лучше не отправлять.

Например:

```text
/api/v1/movies/search?query=Интерстеллар&page=1&limit=20
```

а не:

```text
/api/v1/movies/search?query=Интерстеллар&page=1&limit=20&year_from=&year_to=&rating_from=
```

---

# URL Encoding

Frontend должен корректно кодировать query-параметры.

Например:

```text
Интерстеллар
```

при передаче через HTTP будет URL-encoded.

В JavaScript рекомендуется использовать `URLSearchParams`:

```javascript
const params = new URLSearchParams();

params.set("query", "Интерстеллар");
params.set("page", "1");
params.set("limit", "20");

const url = `/api/v1/movies/search?${params.toString()}`;
```

---

# Пример frontend API client

```javascript
const API_URL = "http://localhost:8080";

async function searchMovies(filters) {
    const params = new URLSearchParams();

    if (filters.query) {
        params.set("query", filters.query);
    }

    if (filters.page) {
        params.set("page", filters.page);
    }

    if (filters.limit) {
        params.set("limit", filters.limit);
    }

    if (filters.year_from != null) {
        params.set("year_from", filters.year_from);
    }

    if (filters.year_to != null) {
        params.set("year_to", filters.year_to);
    }

    if (filters.rating_from != null) {
        params.set("rating_from", filters.rating_from);
    }

    if (filters.rating_to != null) {
        params.set("rating_to", filters.rating_to);
    }

    if (filters.type) {
        params.set("type", filters.type);
    }

    if (filters.sort_field) {
        params.set("sort_field", filters.sort_field);
    }

    if (filters.sort_type != null) {
        params.set("sort_type", filters.sort_type);
    }

    for (const genre of filters.genres ?? []) {
        params.append("genres", genre);
    }

    for (const country of filters.countries ?? []) {
        params.append("countries", country);
    }

    const response = await fetch(
        `${API_URL}/api/v1/movies/search?${params}`
    );

    if (!response.ok) {
        throw new Error(`API error: ${response.status}`);
    }

    return response.json();
}
```

---

# API Structure

```text
GET /health

/api/v1
└── /movies
    ├── GET /search
    ├── GET /:id
    └── GET /:id/player
```

---

# Frontend Pages

API рассчитан как минимум на следующие страницы:

## Главная / каталог

```text
/
```

Использует:

```http
GET /api/v1/movies/search
```

---

## Поиск

Например:

```text
/search?q=Интерстеллар
```

Использует:

```http
GET /api/v1/movies/search?query=Интерстеллар
```

---

## Страница фильма

Например:

```text
/movie/550
```

Использует:

```http
GET /api/v1/movies/550
GET /api/v1/movies/550/player
```

---

# CORS

API поддерживает CORS.

Разрешённые origins задаются через конфигурацию backend.

Frontend должен обращаться к API непосредственно из браузера:

```javascript
fetch("https://example.com/api/v1/movies/search?query=Интерстеллар");
```

Если frontend и backend находятся на разных origins, backend должен разрешать origin frontend-приложения.

---

# Rate Limiting

API использует rate limiter.

Frontend не должен бесконтрольно отправлять запросы.

Для поиска рекомендуется использовать debounce.

Например:

```text
Пользователь вводит:

И
Ин
Инт
Инте
Интер
Интерс
...

                ↓

       debounce 300–500 ms

                ↓

GET /api/v1/movies/search?query=Интерс...
```

Не рекомендуется отправлять HTTP-запрос после каждого нажатия клавиши без debounce.

---

# Ошибки

Frontend должен проверять HTTP status code.

Общий шаблон:

```javascript
const response = await fetch(url);

if (!response.ok) {
    throw new Error(`HTTP ${response.status}`);
}

const data = await response.json();
```

Основные статусы:

| Status | Значение                |
| ------ | ----------------------- |
| `200`  | Успешный запрос         |
| `400`  | Некорректные параметры  |
| `404`  | Фильм не найден         |
| `429`  | Превышен rate limit     |
| `500`  | Внутренняя ошибка API   |
| `502`  | Ошибка внешнего сервиса |

---

# Важное замечание

Точные JSON-схемы ответов зависят от моделей backend.

После добавления актуальных структур:

* `MovieSearchResult`
* `Movie`
* ответа `GetMovie`
* ответа `GetPlayer`

этот раздел README должен содержать реальные примеры JSON для каждого endpoint.

Это позволит frontend-разработчику работать с API без необходимости смотреть исходный код backend.
