package router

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

	"cinema-api/internal/auth"
	"cinema-api/internal/handler"
	"cinema-api/internal/middleware"
	"cinema-api/internal/model"
	"cinema-api/internal/service"
)

// routerTestProvider — заглушка provider для проверки настоящего роутера.
type routerTestProvider struct {
	searchFunc func(
		context.Context,
		model.MovieSearchRequest,
	) (*model.MovieSearchResult, error)

	getMovieFunc func(
		context.Context,
		int64,
	) (*model.Movie, error)
}

func (p *routerTestProvider) GetMovie(
	ctx context.Context,
	id int64,
) (*model.Movie, error) {
	if p.getMovieFunc != nil {
		return p.getMovieFunc(ctx, id)
	}

	return nil, errors.New("GetMovie is not expected")
}

func (p *routerTestProvider) SearchMovies(
	ctx context.Context,
	request model.MovieSearchRequest,
) (*model.MovieSearchResult, error) {
	if p.searchFunc != nil {
		return p.searchFunc(ctx, request)
	}

	return nil, errors.New("SearchMovies is not expected")
}

// newTestRouter собирает production-роутер со всеми зависимостями,
// подменяя только provider фильмов. Это позволяет проверить реальный
// маршрут /api/v1/movies/collections, а не смонтированный отдельно handler.
func newTestRouter(
	t *testing.T,
	provider service.MovieProvider,
) *gin.Engine {
	t.Helper()

	gin.SetMode(gin.TestMode)

	logger := slog.New(
		slog.NewTextHandler(io.Discard, nil),
	)

	movieService := service.NewMovieService(provider, nil, logger)

	movieHandler := handler.NewMovieHandler(movieService)
	videoHandler := handler.NewVideoHandler(
		movieService,
		service.NewVideoService("https://video.example/player"),
	)

	tokens, err := auth.NewTokenManager(
		"0123456789abcdef0123456789abcdef",
		time.Hour,
	)
	if err != nil {
		t.Fatalf("failed to create token manager: %v", err)
	}

	return Setup(
		logger,
		handler.NewHealthHandler(),
		movieHandler,
		videoHandler,
		UserHandlers{
			User:     &handler.UserHandler{},
			Social:   &handler.SocialHandler{},
			Profile:  &handler.ProfileHandler{},
			Messages: &handler.MessageHandler{},
			Events:   &handler.EventHandler{},
		},
		tokens,
		middleware.NewRateLimiter(1000, time.Minute),
		middleware.NewRateLimiter(1000, time.Minute),
		"*",
	)
}

func TestRouterMovieCollectionsGenreList(t *testing.T) {
	providerCalled := false

	provider := &routerTestProvider{
		searchFunc: func(
			context.Context,
			model.MovieSearchRequest,
		) (*model.MovieSearchResult, error) {
			providerCalled = true
			return nil, errors.New("provider must not be called for genre list")
		},
	}

	router := newTestRouter(t, provider)

	w := httptest.NewRecorder()
	req := httptest.NewRequest(
		http.MethodGet,
		"/api/v1/movies/collections",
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

	var resp struct {
		Data []model.MovieCollectionGenre `json:"data"`
	}

	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}

	if len(resp.Data) != len(model.MovieCollectionGenres) {
		t.Fatalf(
			"expected %d genres, got %d",
			len(model.MovieCollectionGenres),
			len(resp.Data),
		)
	}

	if len(resp.Data) != 26 {
		t.Fatalf("expected 26 genres, got %d", len(resp.Data))
	}

	for i, want := range model.MovieCollectionGenres {
		if resp.Data[i].Name != want.Name {
			t.Fatalf(
				"genre %d: expected %q, got %q",
				i,
				want.Name,
				resp.Data[i].Name,
			)
		}
	}

	if providerCalled {
		t.Fatal("provider must not be called for genre list")
	}
}

func TestRouterMovieCollectionsByEncodedGenre(t *testing.T) {
	var got model.MovieSearchRequest
	getMovieCalled := false

	nowYear := time.Now().Year()

	provider := &routerTestProvider{
		searchFunc: func(
			ctx context.Context,
			request model.MovieSearchRequest,
		) (*model.MovieSearchResult, error) {
			got = request

			return &model.MovieSearchResult{
				Docs: []model.Movie{
					{ID: 501, Name: "Драма первая", Year: 1999},
					{ID: 502, Name: "Драма вторая", Year: 2005},
				},
				Total:      2,
				Page:       1,
				Limit:      100,
				TotalPages: 1,
			}, nil
		},
		getMovieFunc: func(
			context.Context,
			int64,
		) (*model.Movie, error) {
			getMovieCalled = true
			return nil, errors.New("collection route must not fall through to /:id")
		},
	}

	router := newTestRouter(t, provider)

	// Русское название жанра должно приходить в query в URL-encoded виде.
	genre := "драма"
	path := "/api/v1/movies/collections?genre=" + url.QueryEscape(genre)

	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, path, nil)

	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf(
			"expected status 200, got %d: %s",
			w.Code,
			w.Body.String(),
		)
	}

	if getMovieCalled {
		t.Fatal("collection route fell through to the dynamic /:id route")
	}

	if len(got.Genres) != 1 || got.Genres[0] != genre {
		t.Fatalf("expected genre %q, got %v", genre, got.Genres)
	}

	if got.YearFrom != 1990 {
		t.Fatalf("expected year_from 1990, got %d", got.YearFrom)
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

	var resp struct {
		Data model.MovieSearchResult `json:"data"`
	}

	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}

	if len(resp.Data.Docs) != 2 {
		t.Fatalf("expected 2 docs, got %d", len(resp.Data.Docs))
	}

	if resp.Data.Docs[0].ID != 501 || resp.Data.Docs[1].ID != 502 {
		t.Fatalf("unexpected docs: %+v", resp.Data.Docs)
	}

	if resp.Data.Total != 2 || resp.Data.Page != 1 || resp.Data.TotalPages != 1 {
		t.Fatalf("unexpected collection metadata: %+v", resp.Data)
	}
}

func TestRouterMovieCollectionsByEncodedGenreWithSpace(t *testing.T) {
	var got model.MovieSearchRequest
	getMovieCalled := false

	provider := &routerTestProvider{
		searchFunc: func(
			ctx context.Context,
			request model.MovieSearchRequest,
		) (*model.MovieSearchResult, error) {
			got = request

			return &model.MovieSearchResult{
				Docs: []model.Movie{
					{ID: 701, Name: "Реальное ТВ", Year: 2010},
				},
				Total:      1,
				Page:       1,
				Limit:      100,
				TotalPages: 1,
			}, nil
		},
		getMovieFunc: func(
			context.Context,
			int64,
		) (*model.Movie, error) {
			getMovieCalled = true
			return nil, errors.New("collection route must not fall through to /:id")
		},
	}

	router := newTestRouter(t, provider)

	// Жанр с пробелом должен корректно декодироваться из query-параметра.
	genre := "реальное ТВ"
	path := "/api/v1/movies/collections?genre=" + url.QueryEscape(genre)

	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, path, nil)

	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf(
			"expected status 200, got %d: %s",
			w.Code,
			w.Body.String(),
		)
	}

	if getMovieCalled {
		t.Fatal("collection route fell through to the dynamic /:id route")
	}

	if len(got.Genres) != 1 || got.Genres[0] != genre {
		t.Fatalf("expected genre %q, got %v", genre, got.Genres)
	}

	var resp struct {
		Data model.MovieSearchResult `json:"data"`
	}

	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}

	if len(resp.Data.Docs) != 1 || resp.Data.Docs[0].ID != 701 {
		t.Fatalf("unexpected docs: %+v", resp.Data.Docs)
	}
}

func TestRouterMovieCollectionsRejectsUnknownGenre(t *testing.T) {
	providerCalled := false

	provider := &routerTestProvider{
		searchFunc: func(
			context.Context,
			model.MovieSearchRequest,
		) (*model.MovieSearchResult, error) {
			providerCalled = true
			return nil, errors.New("provider must not be called for invalid genre")
		},
	}

	router := newTestRouter(t, provider)

	w := httptest.NewRecorder()
	req := httptest.NewRequest(
		http.MethodGet,
		"/api/v1/movies/collections?genre="+url.QueryEscape("несуществующий жанр"),
		nil,
	)

	router.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Fatalf(
			"expected status 400, got %d: %s",
			w.Code,
			w.Body.String(),
		)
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

func TestRouterMovieSearchLimitOver50StillRejected(t *testing.T) {
	providerCalled := false

	provider := &routerTestProvider{
		searchFunc: func(
			context.Context,
			model.MovieSearchRequest,
		) (*model.MovieSearchResult, error) {
			providerCalled = true
			return nil, errors.New("provider must not be called for invalid limit")
		},
	}

	router := newTestRouter(t, provider)

	w := httptest.NewRecorder()
	req := httptest.NewRequest(
		http.MethodGet,
		"/api/v1/movies/search?limit=51",
		nil,
	)

	router.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Fatalf(
			"expected status 400, got %d: %s",
			w.Code,
			w.Body.String(),
		)
	}

	var resp struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}

	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}

	if resp.Error.Code != "INVALID_LIMIT" {
		t.Fatalf(
			"expected code INVALID_LIMIT, got %q",
			resp.Error.Code,
		)
	}

	if providerCalled {
		t.Fatal("provider must not be called for invalid limit")
	}
}

func TestRouterMovieSearchLimit50Unchanged(t *testing.T) {
	var got model.MovieSearchRequest

	provider := &routerTestProvider{
		searchFunc: func(
			ctx context.Context,
			request model.MovieSearchRequest,
		) (*model.MovieSearchResult, error) {
			got = request

			return &model.MovieSearchResult{
				Docs:       []model.Movie{{ID: 1, Name: "Обычный поиск"}},
				Total:      1,
				Page:       request.Page,
				Limit:      request.Limit,
				TotalPages: 1,
			}, nil
		},
	}

	router := newTestRouter(t, provider)

	w := httptest.NewRecorder()
	req := httptest.NewRequest(
		http.MethodGet,
		"/api/v1/movies/search?limit=50&query=test",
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

	if got.Limit != 50 {
		t.Fatalf("expected limit 50, got %d", got.Limit)
	}

	if got.Page != 1 {
		t.Fatalf("expected page 1, got %d", got.Page)
	}

	if got.CollectionGenre != "" {
		t.Fatalf("ordinary search must not use collection mode, got %q", got.CollectionGenre)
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
