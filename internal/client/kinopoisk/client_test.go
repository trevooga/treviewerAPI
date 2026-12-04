package kinopoisk

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"cinema-api/internal/model"
)

func TestClient_GetMovie(t *testing.T) {
	server := httptest.NewServer(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodGet {
				t.Errorf(
					"expected GET, got %s",
					r.Method,
				)
			}

			if r.URL.Path != "/v1.4/movie/550" {
				t.Errorf(
					"unexpected path: %s",
					r.URL.Path,
				)
			}

			if r.Header.Get("X-API-KEY") != "test-api-key" {
				t.Error("expected X-API-KEY header")
			}

			w.Header().Set(
				"Content-Type",
				"application/json",
			)

			_, _ = w.Write([]byte(`{
				"id": 550,
				"name": "Fight Club",
				"alternativeName": "Fight Club",
				"year": 1999,
				"description": "Test description",
				"shortDescription": "Test short description",
				"type": "movie",
				"isSeries": false,
				"movieLength": 139,
				"ageRating": 18,
				"rating": {
					"kp": 8.7,
					"imdb": 8.8,
					"tmdb": 8.4,
					"filmCritics": 8.5,
					"russianFilmCritics": 8.0
				},
				"votes": {
					"kp": 100000,
					"imdb": 200000,
					"tmdb": 300000,
					"filmCritics": 400,
					"russianFilmCritics": 500
				},
				"poster": {
					"url": "https://example.com/poster.jpg",
					"previewUrl": "https://example.com/poster-small.jpg"
				},
				"genres": [
					{
						"name": "драма"
					},
					{
						"name": "триллер"
					}
				],
				"countries": [
					{
						"name": "США"
					}
				]
			}`))
		}),
	)

	defer server.Close()

	httpClient := server.Client()

	client := NewClient(
		httpClient,
		server.URL,
		"test-api-key",
	)

	movie, err := client.GetMovie(
		context.Background(),
		550,
	)

	if err != nil {
		t.Fatalf(
			"expected no error, got %v",
			err,
		)
	}

	if movie == nil {
		t.Fatal("expected movie, got nil")
	}

	if movie.ID != 550 {
		t.Errorf(
			"expected ID 550, got %d",
			movie.ID,
		)
	}

	if movie.Name != "Fight Club" {
		t.Errorf(
			"expected name Fight Club, got %q",
			movie.Name,
		)
	}

	if movie.Year != 1999 {
		t.Errorf(
			"expected year 1999, got %d",
			movie.Year,
		)
	}

	if movie.Rating.KP != 8.7 {
		t.Errorf(
			"expected KP rating 8.7, got %f",
			movie.Rating.KP,
		)
	}

	if movie.Poster == nil {
		t.Fatal("expected poster, got nil")
	}

	if movie.Poster.URL != "https://example.com/poster.jpg" {
		t.Errorf(
			"unexpected poster URL: %s",
			movie.Poster.URL,
		)
	}

	if len(movie.Genres) != 2 {
		t.Fatalf(
			"expected 2 genres, got %d",
			len(movie.Genres),
		)
	}

	if len(movie.Countries) != 1 {
		t.Fatalf(
			"expected 1 country, got %d",
			len(movie.Countries),
		)
	}
}

func TestClient_GetMovie_NotFound(t *testing.T) {
	server := httptest.NewServer(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusNotFound)

			_, _ = w.Write([]byte(`{
				"message": "Movie not found"
			}`))
		}),
	)

	defer server.Close()

	client := NewClient(
		server.Client(),
		server.URL,
		"test-api-key",
	)

	movie, err := client.GetMovie(
		context.Background(),
		550,
	)

	if err == nil {
		t.Fatal("expected error, got nil")
	}

	if movie != nil {
		t.Fatal("expected nil movie, got movie")
	}

	providerErr, ok := err.(*Error)

	if !ok {
		t.Fatalf(
			"expected *Error, got %T",
			err,
		)
	}

	if providerErr.StatusCode != http.StatusNotFound {
		t.Errorf(
			"expected status 404, got %d",
			providerErr.StatusCode,
		)
	}
}

func TestClient_SearchMovies(t *testing.T) {
	server := httptest.NewServer(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodGet {
				t.Errorf(
					"expected GET, got %s",
					r.Method,
				)
			}

			if r.URL.Path != "/v1.4/movie/search" {
				t.Errorf(
					"unexpected path: %s",
					r.URL.Path,
				)
			}

			if r.URL.Query().Get("query") != "Interstellar" {
				t.Errorf(
					"unexpected query: %s",
					r.URL.Query().Get("query"),
				)
			}

			if r.URL.Query().Get("page") != "1" {
				t.Errorf(
					"unexpected page: %s",
					r.URL.Query().Get("page"),
				)
			}

			if r.URL.Query().Get("limit") != "20" {
				t.Errorf(
					"unexpected limit: %s",
					r.URL.Query().Get("limit"),
				)
			}

			if r.Header.Get("X-API-KEY") != "test-api-key" {
				t.Error("expected X-API-KEY header")
			}

			w.Header().Set(
				"Content-Type",
				"application/json",
			)

			_, _ = w.Write([]byte(`{
				"docs": [
					{
						"id": 258687,
						"name": "Интерстеллар",
						"alternativeName": "Interstellar",
						"year": 2014,
						"description": "Test description",
						"type": "movie",
						"isSeries": false,
						"movieLength": 169,
						"ageRating": 12,
						"rating": {
							"kp": 8.6,
							"imdb": 8.7,
							"tmdb": 8.6,
							"filmCritics": 8.5,
							"russianFilmCritics": 8.4
						},
						"votes": {
							"kp": 100000,
							"imdb": 200000,
							"tmdb": 300000,
							"filmCritics": 400,
							"russianFilmCritics": 500
						},
						"genres": [
							{
								"name": "фантастика"
							}
						],
						"countries": [
							{
								"name": "США"
							}
						]
					}
				],
				"total": 1,
				"limit": 20,
				"page": 1,
				"pages": 1
			}`))
		}),
	)

	defer server.Close()

	client := NewClient(
		server.Client(),
		server.URL,
		"test-api-key",
	)

	result, err := client.SearchMovies(
		context.Background(),
		model.MovieSearchRequest{
			Query: "Interstellar",
			Page:  1,
			Limit: 20,
		},
	)

	if err != nil {
		t.Fatalf(
			"expected no error, got %v",
			err,
		)
	}

	if result == nil {
		t.Fatal("expected result, got nil")
	}

	if result.Total != 1 {
		t.Errorf(
			"expected total 1, got %d",
			result.Total,
		)
	}

	if result.Page != 1 {
		t.Errorf(
			"expected page 1, got %d",
			result.Page,
		)
	}

	if result.Limit != 20 {
		t.Errorf(
			"expected limit 20, got %d",
			result.Limit,
		)
	}

	if result.TotalPages != 1 {
		t.Errorf(
			"expected total pages 1, got %d",
			result.TotalPages,
		)
	}

	if len(result.Docs) != 1 {
		t.Fatalf(
			"expected 1 movie, got %d",
			len(result.Docs),
		)
	}

	movie := result.Docs[0]

	if movie.ID != 258687 {
		t.Errorf(
			"expected movie ID 258687, got %d",
			movie.ID,
		)
	}

	if movie.Name != "Интерстеллар" {
		t.Errorf(
			"unexpected movie name: %s",
			movie.Name,
		)
	}
}

func TestClient_SearchMovies_Collection(t *testing.T) {
	expectedYear := "1990-" + strconv.Itoa(time.Now().Year())

	server := httptest.NewServer(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodGet {
				t.Errorf(
					"expected GET, got %s",
					r.Method,
				)
			}

			if r.URL.Path != "/v1.4/movie" {
				t.Errorf(
					"unexpected path: %s",
					r.URL.Path,
				)
			}

			if r.Header.Get("X-API-KEY") != "test-api-key" {
				t.Error("expected X-API-KEY header")
			}

			query := r.URL.Query()

			genres := query["genres.name"]

			if len(genres) != 1 || genres[0] != "драма" {
				t.Errorf(
					"expected single genre драма, got %v",
					genres,
				)
			}

			if got := query.Get("year"); got != expectedYear {
				t.Errorf(
					"expected year %q, got %q",
					expectedYear,
					got,
				)
			}

			if got := query.Get("sortField"); got != "rating.kp" {
				t.Errorf(
					"expected sortField rating.kp, got %q",
					got,
				)
			}

			if got := query.Get("sortType"); got != "-1" {
				t.Errorf(
					"expected sortType -1, got %q",
					got,
				)
			}

			if got := query.Get("page"); got != "1" {
				t.Errorf(
					"expected page 1, got %q",
					got,
				)
			}

			if got := query.Get("limit"); got != "50" {
				t.Errorf(
					"expected limit 50, got %q",
					got,
				)
			}

			// Параметры обычного поиска не должны попадать
			// в запрос подборки.
			for _, param := range []string{
				"query",
				"rating.kp",
				"type",
				"countries.name",
			} {
				if got := query.Get(param); got != "" {
					t.Errorf(
						"unexpected %s parameter: %q",
						param,
						got,
					)
				}
			}

			w.Header().Set(
				"Content-Type",
				"application/json",
			)

			_, _ = w.Write([]byte(`{
				"docs": [
					{
						"id": 1,
						"name": "Первый",
						"year": 1995,
						"rating": {
							"kp": 9.1
						},
						"genres": [
							{
								"name": "драма"
							}
						]
					},
					{
						"id": 2,
						"name": "Второй",
						"year": 2001,
						"rating": {
							"kp": 8.8
						},
						"genres": [
							{
								"name": "драма"
							}
						]
					}
				],
				"total": 300,
				"limit": 50,
				"page": 1,
				"pages": 6
			}`))
		}),
	)

	defer server.Close()

	client := NewClient(
		server.Client(),
		server.URL,
		"test-api-key",
	)

	result, err := client.SearchMovies(
		context.Background(),
		model.MovieSearchRequest{
			CollectionGenre: "драма",
		},
	)

	if err != nil {
		t.Fatalf(
			"expected no error, got %v",
			err,
		)
	}

	if result == nil {
		t.Fatal("expected result, got nil")
	}

	if result.Total != 300 {
		t.Errorf(
			"expected total 300, got %d",
			result.Total,
		)
	}

	if result.Page != 1 {
		t.Errorf(
			"expected page 1, got %d",
			result.Page,
		)
	}

	if result.Limit != 50 {
		t.Errorf(
			"expected limit 50, got %d",
			result.Limit,
		)
	}

	if result.TotalPages != 6 {
		t.Errorf(
			"expected total pages 6, got %d",
			result.TotalPages,
		)
	}

	if len(result.Docs) != 2 {
		t.Fatalf(
			"expected 2 movies, got %d",
			len(result.Docs),
		)
	}

	// Клиент не пересортировывает результаты provider:
	// порядок по рейтингу Кинопоиска сохраняется.
	if result.Docs[0].ID != 1 || result.Docs[0].Rating.KP != 9.1 {
		t.Errorf(
			"unexpected first movie: %+v",
			result.Docs[0],
		)
	}

	if result.Docs[1].ID != 2 || result.Docs[1].Rating.KP != 8.8 {
		t.Errorf(
			"unexpected second movie: %+v",
			result.Docs[1],
		)
	}
}

func TestClient_SearchMovies_CollectionPagination(t *testing.T) {
	server := httptest.NewServer(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			query := r.URL.Query()

			if got := query.Get("genres.name"); got != "фэнтези" {
				t.Errorf(
					"unexpected genre: %q",
					got,
				)
			}

			if got := query.Get("page"); got != "2" {
				t.Errorf(
					"expected page 2, got %q",
					got,
				)
			}

			if got := query.Get("limit"); got != "25" {
				t.Errorf(
					"expected limit 25, got %q",
					got,
				)
			}

			w.Header().Set(
				"Content-Type",
				"application/json",
			)

			_, _ = w.Write([]byte(`{
				"docs": [],
				"total": 0,
				"limit": 25,
				"page": 2,
				"pages": 0
			}`))
		}),
	)

	defer server.Close()

	client := NewClient(
		server.Client(),
		server.URL,
		"test-api-key",
	)

	result, err := client.SearchMovies(
		context.Background(),
		model.MovieSearchRequest{
			CollectionGenre: "фэнтези",
			Page:            2,
			Limit:           25,
		},
	)

	if err != nil {
		t.Fatalf(
			"expected no error, got %v",
			err,
		)
	}

	if result == nil {
		t.Fatal("expected result, got nil")
	}

	if result.Page != 2 {
		t.Errorf(
			"expected page 2, got %d",
			result.Page,
		)
	}

	if result.Limit != 25 {
		t.Errorf(
			"expected limit 25, got %d",
			result.Limit,
		)
	}

	if len(result.Docs) != 0 {
		t.Fatalf(
			"expected no movies, got %d",
			len(result.Docs),
		)
	}
}

func TestClient_SearchMovies_CollectionIgnoresRegularFilters(t *testing.T) {
	expectedYear := "1990-" + strconv.Itoa(time.Now().Year())

	server := httptest.NewServer(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			query := r.URL.Query()

			if got := query.Get("genres.name"); got != "драма" {
				t.Errorf(
					"unexpected genre: %q",
					got,
				)
			}

			if got := query.Get("year"); got != expectedYear {
				t.Errorf(
					"expected year %q, got %q",
					expectedYear,
					got,
				)
			}

			if got := query.Get("sortField"); got != "rating.kp" {
				t.Errorf(
					"unexpected sortField: %q",
					got,
				)
			}

			if got := query.Get("sortType"); got != "-1" {
				t.Errorf(
					"unexpected sortType: %q",
					got,
				)
			}

			for _, param := range []string{
				"query",
				"rating.kp",
				"type",
				"countries.name",
			} {
				if got := query.Get(param); got != "" {
					t.Errorf(
						"unexpected %s parameter: %q",
						param,
						got,
					)
				}
			}

			w.Header().Set(
				"Content-Type",
				"application/json",
			)

			_, _ = w.Write([]byte(`{
				"docs": [],
				"total": 0,
				"limit": 10,
				"page": 1,
				"pages": 0
			}`))
		}),
	)

	defer server.Close()

	client := NewClient(
		server.Client(),
		server.URL,
		"test-api-key",
	)

	// Все поля обычного поиска должны быть заменены
	// фиксированными параметрами подборки.
	result, err := client.SearchMovies(
		context.Background(),
		model.MovieSearchRequest{
			CollectionGenre: " драма ",
			Query:           "что-то",
			Genres:          []string{"комедия"},
			Countries:       []string{"США"},
			Type:            "tv-series",
			YearFrom:        2000,
			YearTo:          2005,
			RatingFrom:      7,
			RatingTo:        9,
			SortField:       "year",
			SortType:        1,
			Page:            1,
			Limit:           10,
		},
	)

	if err != nil {
		t.Fatalf(
			"expected no error, got %v",
			err,
		)
	}

	if result == nil {
		t.Fatal("expected result, got nil")
	}
}

func TestClient_SearchMovies_CollectionInvalidGenre(t *testing.T) {
	var called atomic.Bool

	server := httptest.NewServer(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			called.Store(true)

			w.Header().Set(
				"Content-Type",
				"application/json",
			)

			_, _ = w.Write([]byte(`{
				"docs": [],
				"total": 0,
				"limit": 50,
				"page": 1,
				"pages": 0
			}`))
		}),
	)

	defer server.Close()

	client := NewClient(
		server.Client(),
		server.URL,
		"test-api-key",
	)

	result, err := client.SearchMovies(
		context.Background(),
		model.MovieSearchRequest{
			CollectionGenre: "несуществующий жанр",
		},
	)

	if !errors.Is(err, ErrInvalidCollectionGenre) {
		t.Fatalf(
			"expected ErrInvalidCollectionGenre, got %v",
			err,
		)
	}

	if result != nil {
		t.Fatal("expected nil result, got result")
	}

	if called.Load() {
		t.Fatal(
			"provider must not be called for an invalid genre",
		)
	}
}
