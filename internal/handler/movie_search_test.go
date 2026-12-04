package handler

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"cinema-api/internal/model"
	"cinema-api/internal/service"
)

func TestParseMovieSort(t *testing.T) {
	cases := []struct {
		in        string
		wantField string
		wantType  int
		wantErr   bool
	}{
		{"", "", 0, false},
		{"rating_desc", "rating.kp", -1, false},
		{"rating_asc", "rating.kp", 1, false},
		{"year_desc", "year", -1, false},
		{"year_asc", "year", 1, false},
		{"votes_desc", "votes.kp", -1, false},
		{"name", "", 0, true},
	}

	for _, tc := range cases {
		field, typ, err := parseMovieSort(tc.in)
		if (err != nil) != tc.wantErr {
			t.Fatalf("parseMovieSort(%q) err = %v", tc.in, err)
		}
		if field != tc.wantField || int(typ) != tc.wantType {
			t.Fatalf("parseMovieSort(%q) = %q, %d", tc.in, field, typ)
		}
	}
}

func TestIsValidMovieType(t *testing.T) {
	for _, v := range []string{"movie", "tv-series", "cartoon", "animated-series", "anime"} {
		if !isValidMovieType(v) {
			t.Fatalf("%q must be valid", v)
		}
	}
	if isValidMovieType("podcast") {
		t.Fatal("podcast must be invalid")
	}
}

func TestParsePositiveInt(t *testing.T) {
	if v, err := parsePositiveInt("", 7); err != nil || v != 7 {
		t.Fatalf("default: %d, %v", v, err)
	}
	if v, err := parsePositiveInt("3", 7); err != nil || v != 3 {
		t.Fatalf("value: %d, %v", v, err)
	}
	for _, bad := range []string{"abc", "0", "-1"} {
		if _, err := parsePositiveInt(bad, 7); err == nil {
			t.Fatalf("%q must be rejected", bad)
		}
	}
}

// -----------------------------------------------------------------------------
// Подборки фильмов по жанрам.
// -----------------------------------------------------------------------------

// movieSearchTestProvider — заглушка provider для тестов
// поиска и подборок фильмов.
type movieSearchTestProvider struct {
	searchFunc func(
		context.Context,
		model.MovieSearchRequest,
	) (*model.MovieSearchResult, error)
}

func (p *movieSearchTestProvider) GetMovie(
	ctx context.Context,
	id int64,
) (*model.Movie, error) {
	return nil, errors.New("GetMovie is not expected in search tests")
}

func (p *movieSearchTestProvider) SearchMovies(
	ctx context.Context,
	request model.MovieSearchRequest,
) (*model.MovieSearchResult, error) {
	return p.searchFunc(ctx, request)
}

// newMovieSearchTestHandler собирает MovieHandler со сконструированным
// из заглушки provider реальным MovieService.
func newMovieSearchTestHandler(
	provider service.MovieProvider,
) *MovieHandler {
	logger := slog.New(
		slog.NewTextHandler(io.Discard, nil),
	)

	return NewMovieHandler(
		service.NewMovieService(provider, nil, logger),
	)
}

// newMovieCollectionsRouter регистрирует только маршруты подборок,
// чтобы проверять MovieCollections через настоящий HTTP роутер.
func newMovieCollectionsRouter(
	provider service.MovieProvider,
) *gin.Engine {
	gin.SetMode(gin.TestMode)

	h := newMovieSearchTestHandler(provider)

	r := gin.New()
	r.GET("/api/v1/movies/collections", h.MovieCollections)
	r.GET("/api/v1/movies/collections/:genre", h.MovieCollections)

	return r
}

// searchTestMovieIDs возвращает срез фильмов с последовательными ID.
func searchTestMovieIDs(start, end int64) []model.Movie {
	docs := make([]model.Movie, 0, end-start+1)

	for id := start; id <= end; id++ {
		docs = append(docs, model.Movie{ID: id})
	}

	return docs
}

func TestCollectionGenreNamesCount(t *testing.T) {
	if len(collectionGenreNames) != 26 {
		t.Fatalf(
			"expected 26 collection genres, got %d",
			len(collectionGenreNames),
		)
	}
}

func TestIsCollectionGenre(t *testing.T) {
	for _, genre := range collectionGenreNames {
		if !isCollectionGenre(genre) {
			t.Fatalf("genre %q must be supported", genre)
		}
	}

	invalid := []string{
		"",
		"подкаст",
		"боевик ",
		" Боевик",
		"драма,комедия",
		"реальное ТВ ",
		"триллеры",
	}

	for _, genre := range invalid {
		if isCollectionGenre(genre) {
			t.Fatalf("genre %q must not be supported", genre)
		}
	}
}

func TestMovieCollectionGenreList(t *testing.T) {
	genres := movieCollectionGenreList()

	if len(genres) != len(collectionGenreNames) {
		t.Fatalf(
			"expected %d genres, got %d",
			len(collectionGenreNames),
			len(genres),
		)
	}

	for i, name := range collectionGenreNames {
		if genres[i].Name != name {
			t.Fatalf(
				"genre %d: expected %q, got %q",
				i,
				name,
				genres[i].Name,
			)
		}
	}
}

func TestCollectionMoviesRequestParams(t *testing.T) {
	var got model.MovieSearchRequest

	nowYear := time.Now().Year()

	provider := &movieSearchTestProvider{
		searchFunc: func(
			ctx context.Context,
			request model.MovieSearchRequest,
		) (*model.MovieSearchResult, error) {
			got = request

			return &model.MovieSearchResult{}, nil
		},
	}

	h := newMovieSearchTestHandler(provider)

	if _, err := h.collectionMovies(
		context.Background(),
		"драма",
	); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(got.Genres) != 1 || got.Genres[0] != "драма" {
		t.Fatalf("expected genre драма, got %v", got.Genres)
	}

	if got.YearFrom != collectionMinYear {
		t.Fatalf(
			"expected year_from %d, got %d",
			collectionMinYear,
			got.YearFrom,
		)
	}

	if got.YearTo != nowYear {
		t.Fatalf("expected year_to %d, got %d", nowYear, got.YearTo)
	}

	if got.SortField != "rating.kp" || got.SortType != -1 {
		t.Fatalf(
			"expected rating.kp descending, got %q, %d",
			got.SortField,
			got.SortType,
		)
	}

	if got.Page != 1 || got.Limit != collectionPageSize {
		t.Fatalf(
			"expected page 1 limit %d, got %d, %d",
			collectionPageSize,
			got.Page,
			got.Limit,
		)
	}
}

func TestCollectionMoviesCapAt100(t *testing.T) {
	calls := 0

	provider := &movieSearchTestProvider{
		searchFunc: func(
			ctx context.Context,
			request model.MovieSearchRequest,
		) (*model.MovieSearchResult, error) {
			calls++

			start := int64(
				(request.Page-1)*collectionPageSize + 1,
			)
			end := int64(request.Page * collectionPageSize)

			return &model.MovieSearchResult{
				Docs:       searchTestMovieIDs(start, end),
				Total:      collectionPageSize,
				Page:       request.Page,
				Limit:      collectionPageSize,
				TotalPages: 10,
			}, nil
		},
	}

	h := newMovieSearchTestHandler(provider)

	result, err := h.collectionMovies(
		context.Background(),
		"драма",
	)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(result.Docs) != collectionLimit {
		t.Fatalf(
			"expected %d movies, got %d",
			collectionLimit,
			len(result.Docs),
		)
	}

	if calls != 2 {
		t.Fatalf("expected 2 provider calls, got %d", calls)
	}

	for i := 1; i <= collectionLimit; i++ {
		if result.Docs[i-1].ID != int64(i) {
			t.Fatalf(
				"movie %d: expected ID %d, got %d",
				i,
				i,
				result.Docs[i-1].ID,
			)
		}
	}
}

func TestCollectionMoviesDeduplicates(t *testing.T) {
	provider := &movieSearchTestProvider{
		searchFunc: func(
			ctx context.Context,
			request model.MovieSearchRequest,
		) (*model.MovieSearchResult, error) {
			switch request.Page {
			case 1:
				return &model.MovieSearchResult{
					Docs:       searchTestMovieIDs(1, collectionPageSize),
					Total:      collectionPageSize,
					Page:       1,
					Limit:      collectionPageSize,
					TotalPages: 2,
				}, nil

			case 2:
				// Пересекается с первой страницей одним фильмом.
				return &model.MovieSearchResult{
					Docs: searchTestMovieIDs(
						collectionPageSize,
						2*collectionPageSize-1,
					),
					Total:      collectionPageSize,
					Page:       2,
					Limit:      collectionPageSize,
					TotalPages: 2,
				}, nil

			default:
				t.Fatalf("unexpected page: %d", request.Page)
				return nil, nil
			}
		},
	}

	h := newMovieSearchTestHandler(provider)

	result, err := h.collectionMovies(
		context.Background(),
		"драма",
	)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// 50 + 49 уникальных (50-й дублируется).
	want := 2*collectionPageSize - 1

	if len(result.Docs) != want {
		t.Fatalf("expected %d movies, got %d", want, len(result.Docs))
	}

	for i := 1; i <= want; i++ {
		if result.Docs[i-1].ID != int64(i) {
			t.Fatalf(
				"movie %d: expected ID %d, got %d",
				i,
				i,
				result.Docs[i-1].ID,
			)
		}
	}
}

func TestCollectionMoviesStopsWhenProviderExhausted(t *testing.T) {
	calls := 0

	provider := &movieSearchTestProvider{
		searchFunc: func(
			ctx context.Context,
			request model.MovieSearchRequest,
		) (*model.MovieSearchResult, error) {
			calls++

			return &model.MovieSearchResult{
				Docs:       searchTestMovieIDs(1, 7),
				Total:      7,
				Page:       request.Page,
				Limit:      collectionPageSize,
				TotalPages: 0,
			}, nil
		},
	}

	h := newMovieSearchTestHandler(provider)

	result, err := h.collectionMovies(
		context.Background(),
		"драма",
	)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(result.Docs) != 7 {
		t.Fatalf("expected 7 movies, got %d", len(result.Docs))
	}

	if calls != 1 {
		t.Fatalf("expected 1 provider call, got %d", calls)
	}
}

func TestCollectionMoviesStopsAtTotalPages(t *testing.T) {
	calls := 0

	provider := &movieSearchTestProvider{
		searchFunc: func(
			ctx context.Context,
			request model.MovieSearchRequest,
		) (*model.MovieSearchResult, error) {
			calls++

			return &model.MovieSearchResult{
				Docs:       searchTestMovieIDs(1, collectionPageSize),
				Total:      collectionPageSize,
				Page:       request.Page,
				Limit:      collectionPageSize,
				TotalPages: 1,
			}, nil
		},
	}

	h := newMovieSearchTestHandler(provider)

	result, err := h.collectionMovies(
		context.Background(),
		"драма",
	)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(result.Docs) != collectionPageSize {
		t.Fatalf(
			"expected %d movies, got %d",
			collectionPageSize,
			len(result.Docs),
		)
	}

	if calls != 1 {
		t.Fatalf("expected 1 provider call, got %d", calls)
	}
}

func TestCollectionMoviesProviderError(t *testing.T) {
	expectedErr := errors.New("provider error")

	provider := &movieSearchTestProvider{
		searchFunc: func(
			ctx context.Context,
			request model.MovieSearchRequest,
		) (*model.MovieSearchResult, error) {
			return nil, expectedErr
		},
	}

	h := newMovieSearchTestHandler(provider)

	if _, err := h.collectionMovies(
		context.Background(),
		"драма",
	); !errors.Is(err, expectedErr) {
		t.Fatalf("expected error %v, got %v", expectedErr, err)
	}
}

func TestCollectionMoviesNilResult(t *testing.T) {
	provider := &movieSearchTestProvider{
		searchFunc: func(
			ctx context.Context,
			request model.MovieSearchRequest,
		) (*model.MovieSearchResult, error) {
			return nil, nil
		},
	}

	h := newMovieSearchTestHandler(provider)

	if _, err := h.collectionMovies(
		context.Background(),
		"драма",
	); err == nil {
		t.Fatal("expected error for nil result, got nil")
	}
}

func TestMovieCollectionsHandlerGenreList(t *testing.T) {
	providerCalled := false

	provider := &movieSearchTestProvider{
		searchFunc: func(
			ctx context.Context,
			request model.MovieSearchRequest,
		) (*model.MovieSearchResult, error) {
			providerCalled = true

			return nil, errors.New(
				"provider must not be called for genre list",
			)
		},
	}

	router := newMovieCollectionsRouter(provider)

	w := httptest.NewRecorder()

	req := httptest.NewRequest(
		http.MethodGet,
		"/api/v1/movies/collections",
		nil,
	)

	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", w.Code)
	}

	var resp struct {
		Data []movieCollectionGenre `json:"data"`
	}

	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}

	if len(resp.Data) != len(collectionGenreNames) {
		t.Fatalf(
			"expected %d genres, got %d",
			len(collectionGenreNames),
			len(resp.Data),
		)
	}

	for i, name := range collectionGenreNames {
		if resp.Data[i].Name != name {
			t.Fatalf(
				"genre %d: expected %q, got %q",
				i,
				name,
				resp.Data[i].Name,
			)
		}
	}

	if providerCalled {
		t.Fatal("provider must not be called for genre list")
	}
}

func TestMovieCollectionsHandlerByGenre(t *testing.T) {
	var got model.MovieSearchRequest

	provider := &movieSearchTestProvider{
		searchFunc: func(
			ctx context.Context,
			request model.MovieSearchRequest,
		) (*model.MovieSearchResult, error) {
			got = request

			return &model.MovieSearchResult{
				Docs:       []model.Movie{{ID: 1, Name: "Драма"}},
				Total:      1,
				Page:       1,
				Limit:      collectionPageSize,
				TotalPages: 1,
			}, nil
		},
	}

	router := newMovieCollectionsRouter(provider)

	w := httptest.NewRecorder()

	req := httptest.NewRequest(
		http.MethodGet,
		"/api/v1/movies/collections?genre=драма",
		nil,
	)

	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf(
			"expected status 200, got %d: %s",
			w.Code,
			w.Body.String(),
		)
	}

	if len(got.Genres) != 1 || got.Genres[0] != "драма" {
		t.Fatalf("expected genre драма, got %v", got.Genres)
	}

	var resp struct {
		Data model.MovieSearchResult `json:"data"`
	}

	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}

	if len(resp.Data.Docs) != 1 || resp.Data.Docs[0].ID != 1 {
		t.Fatalf("unexpected docs: %+v", resp.Data.Docs)
	}
}

func TestMovieCollectionsHandlerByGenrePath(t *testing.T) {
	var got string

	provider := &movieSearchTestProvider{
		searchFunc: func(
			ctx context.Context,
			request model.MovieSearchRequest,
		) (*model.MovieSearchResult, error) {
			if len(request.Genres) > 0 {
				got = request.Genres[0]
			}

			return &model.MovieSearchResult{
				Docs:       []model.Movie{{ID: 2}},
				Total:      1,
				Page:       1,
				Limit:      collectionPageSize,
				TotalPages: 1,
			}, nil
		},
	}

	router := newMovieCollectionsRouter(provider)

	w := httptest.NewRecorder()

	req := httptest.NewRequest(
		http.MethodGet,
		"/api/v1/movies/collections/"+url.PathEscape("драма"),
		nil,
	)

	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf(
			"expected status 200, got %d: %s",
			w.Code,
			w.Body.String(),
		)
	}

	if got != "драма" {
		t.Fatalf("expected genre драма, got %q", got)
	}
}

func TestMovieCollectionsHandlerInvalidGenre(t *testing.T) {
	providerCalled := false

	provider := &movieSearchTestProvider{
		searchFunc: func(
			ctx context.Context,
			request model.MovieSearchRequest,
		) (*model.MovieSearchResult, error) {
			providerCalled = true

			return nil, errors.New(
				"provider must not be called for invalid genre",
			)
		},
	}

	router := newMovieCollectionsRouter(provider)

	w := httptest.NewRecorder()

	req := httptest.NewRequest(
		http.MethodGet,
		"/api/v1/movies/collections?genre=подкаст",
		nil,
	)

	router.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected status 400, got %d", w.Code)
	}

	var resp struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}

	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}

	if resp.Error.Code != "INVALID_GENRE" {
		t.Fatalf(
			"expected code INVALID_GENRE, got %q",
			resp.Error.Code,
		)
	}

	if providerCalled {
		t.Fatal("provider must not be called for invalid genre")
	}
}

func TestMovieCollectionsHandlerProviderError(t *testing.T) {
	provider := &movieSearchTestProvider{
		searchFunc: func(
			ctx context.Context,
			request model.MovieSearchRequest,
		) (*model.MovieSearchResult, error) {
			return nil, errors.New("provider failure")
		},
	}

	router := newMovieCollectionsRouter(provider)

	w := httptest.NewRecorder()

	req := httptest.NewRequest(
		http.MethodGet,
		"/api/v1/movies/collections?genre=драма",
		nil,
	)

	router.ServeHTTP(w, req)

	if w.Code != http.StatusInternalServerError {
		t.Fatalf("expected status 500, got %d", w.Code)
	}

	var resp struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}

	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}

	if resp.Error.Code != "INTERNAL_ERROR" {
		t.Fatalf(
			"expected code INTERNAL_ERROR, got %q",
			resp.Error.Code,
		)
	}
}
