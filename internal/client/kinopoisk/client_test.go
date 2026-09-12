package kinopoisk

import (
	"cinema-api/internal/model"
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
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
