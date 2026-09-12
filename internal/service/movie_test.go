package service

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"cinema-api/internal/model"
)

type mockMovieProvider struct {
	getMovieFunc    func(context.Context, int64) (*model.Movie, error)
	searchMovieFunc func(context.Context, model.MovieSearchRequest) (*model.MovieSearchResult, error)
}

func (m *mockMovieProvider) GetMovie(
	ctx context.Context,
	id int64,
) (*model.Movie, error) {
	return m.getMovieFunc(ctx, id)
}

func (m *mockMovieProvider) SearchMovies(
	ctx context.Context,
	request model.MovieSearchRequest,
) (*model.MovieSearchResult, error) {
	return m.searchMovieFunc(ctx, request)
}

type mockMovieCache struct {
	getFunc    func(context.Context, int64) (*model.Movie, bool, error)
	setFunc    func(context.Context, *model.Movie) error
	deleteFunc func(context.Context, int64) error
}

func (m *mockMovieCache) Get(
	ctx context.Context,
	id int64,
) (*model.Movie, bool, error) {
	if m.getFunc == nil {
		return nil, false, nil
	}

	return m.getFunc(ctx, id)
}

func (m *mockMovieCache) Set(
	ctx context.Context,
	movie *model.Movie,
) error {
	if m.setFunc == nil {
		return nil
	}

	return m.setFunc(ctx, movie)
}

func (m *mockMovieCache) Delete(
	ctx context.Context,
	id int64,
) error {
	if m.deleteFunc == nil {
		return nil
	}

	return m.deleteFunc(ctx, id)
}

func TestMovieServiceGetMovie(t *testing.T) {
	expectedMovie := &model.Movie{
		ID:   550,
		Name: "Бойцовский клуб",
	}

	provider := &mockMovieProvider{
		getMovieFunc: func(
			ctx context.Context,
			id int64,
		) (*model.Movie, error) {
			if id != 550 {
				t.Fatalf("unexpected movie ID: %d", id)
			}

			return expectedMovie, nil
		},
	}

	cacheMock := &mockMovieCache{
		getFunc: func(
			ctx context.Context,
			id int64,
		) (*model.Movie, bool, error) {
			return nil, false, nil
		},
	}

	service := NewMovieService(
		provider,
		cacheMock,
		slog.Default(),
	)

	movie, err := service.GetMovie(
		context.Background(),
		550,
	)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if movie == nil {
		t.Fatal("expected movie, got nil")
	}

	if movie.ID != expectedMovie.ID {
		t.Fatalf(
			"expected movie ID %d, got %d",
			expectedMovie.ID,
			movie.ID,
		)
	}

	if movie.Name != expectedMovie.Name {
		t.Fatalf(
			"expected movie name %q, got %q",
			expectedMovie.Name,
			movie.Name,
		)
	}
}

func TestMovieServiceGetMovieProviderError(t *testing.T) {
	expectedErr := errors.New("provider error")

	provider := &mockMovieProvider{
		getMovieFunc: func(
			ctx context.Context,
			id int64,
		) (*model.Movie, error) {
			return nil, expectedErr
		},
	}

	cacheMock := &mockMovieCache{
		getFunc: func(
			ctx context.Context,
			id int64,
		) (*model.Movie, bool, error) {
			return nil, false, nil
		},
	}

	service := NewMovieService(
		provider,
		cacheMock,
		slog.Default(),
	)

	movie, err := service.GetMovie(
		context.Background(),
		550,
	)

	if !errors.Is(err, expectedErr) {
		t.Fatalf(
			"expected error %v, got %v",
			expectedErr,
			err,
		)
	}

	if movie != nil {
		t.Fatalf(
			"expected nil movie, got %+v",
			movie,
		)
	}
}

func TestMovieServiceGetMovieCacheHit(t *testing.T) {
	expectedMovie := &model.Movie{
		ID:   550,
		Name: "Бойцовский клуб",
	}

	providerCalled := false

	provider := &mockMovieProvider{
		getMovieFunc: func(
			ctx context.Context,
			id int64,
		) (*model.Movie, error) {
			providerCalled = true

			return nil, errors.New(
				"provider should not be called on cache hit",
			)
		},
	}

	cacheMock := &mockMovieCache{
		getFunc: func(
			ctx context.Context,
			id int64,
		) (*model.Movie, bool, error) {
			return expectedMovie, true, nil
		},
	}

	service := NewMovieService(
		provider,
		cacheMock,
		slog.Default(),
	)

	movie, err := service.GetMovie(
		context.Background(),
		550,
	)

	if err != nil {
		t.Fatalf(
			"unexpected error: %v",
			err,
		)
	}

	if movie == nil {
		t.Fatal("expected movie, got nil")
	}

	if movie.ID != expectedMovie.ID {
		t.Fatalf(
			"expected movie ID %d, got %d",
			expectedMovie.ID,
			movie.ID,
		)
	}

	if providerCalled {
		t.Fatal(
			"provider was called despite cache hit",
		)
	}
}

func TestMovieServiceGetMovieCacheMissAndSet(
	t *testing.T,
) {
	expectedMovie := &model.Movie{
		ID:   550,
		Name: "Бойцовский клуб",
	}

	var cachedMovie *model.Movie

	provider := &mockMovieProvider{
		getMovieFunc: func(
			ctx context.Context,
			id int64,
		) (*model.Movie, error) {
			return expectedMovie, nil
		},
	}

	cacheMock := &mockMovieCache{
		getFunc: func(
			ctx context.Context,
			id int64,
		) (*model.Movie, bool, error) {
			return nil, false, nil
		},

		setFunc: func(
			ctx context.Context,
			movie *model.Movie,
		) error {
			cachedMovie = movie
			return nil
		},
	}

	service := NewMovieService(
		provider,
		cacheMock,
		slog.Default(),
	)

	movie, err := service.GetMovie(
		context.Background(),
		550,
	)

	if err != nil {
		t.Fatalf(
			"unexpected error: %v",
			err,
		)
	}

	if movie == nil {
		t.Fatal("expected movie, got nil")
	}

	if cachedMovie == nil {
		t.Fatal("expected movie to be cached")
	}

	if cachedMovie.ID != expectedMovie.ID {
		t.Fatalf(
			"expected cached movie ID %d, got %d",
			expectedMovie.ID,
			cachedMovie.ID,
		)
	}
}

func TestMovieServiceSearchMovies(t *testing.T) {
	expectedResult := &model.MovieSearchResult{
		Docs: []model.Movie{
			{
				ID:   550,
				Name: "Бойцовский клуб",
			},
		},
		Total:      1,
		Page:       1,
		Limit:      20,
		TotalPages: 1,
	}

	expectedRequest := model.MovieSearchRequest{
		Query: "бойцовский клуб",
		Page:  1,
		Limit: 20,
	}

	provider := &mockMovieProvider{
		searchMovieFunc: func(
			ctx context.Context,
			request model.MovieSearchRequest,
		) (*model.MovieSearchResult, error) {
			if request.Query != expectedRequest.Query {
				t.Fatalf(
					"expected query %q, got %q",
					expectedRequest.Query,
					request.Query,
				)
			}

			if request.Page != expectedRequest.Page {
				t.Fatalf(
					"expected page %d, got %d",
					expectedRequest.Page,
					request.Page,
				)
			}

			if request.Limit != expectedRequest.Limit {
				t.Fatalf(
					"expected limit %d, got %d",
					expectedRequest.Limit,
					request.Limit,
				)
			}

			return expectedResult, nil
		},
	}

	cacheMock := &mockMovieCache{}

	service := NewMovieService(
		provider,
		cacheMock,
		slog.Default(),
	)

	result, err := service.SearchMovies(
		context.Background(),
		expectedRequest,
	)

	if err != nil {
		t.Fatalf(
			"unexpected error: %v",
			err,
		)
	}

	if result == nil {
		t.Fatal("expected result, got nil")
	}

	if result.Total != expectedResult.Total {
		t.Fatalf(
			"expected total %d, got %d",
			expectedResult.Total,
			result.Total,
		)
	}

	if len(result.Docs) != 1 {
		t.Fatalf(
			"expected 1 movie, got %d",
			len(result.Docs),
		)
	}

	if result.Docs[0].ID != 550 {
		t.Fatalf(
			"expected movie ID 550, got %d",
			result.Docs[0].ID,
		)
	}
}

func TestMovieService_GetMovie_Singleflight(t *testing.T) {
	t.Parallel()

	const requests = 20

	movie := &model.Movie{
		ID:   550,
		Name: "Избавление",
	}

	var providerCalls atomic.Int32

	provider := &mockMovieProvider{
		getMovieFunc: func(
			ctx context.Context,
			id int64,
		) (*model.Movie, error) {

			providerCalls.Add(1)

			// Имитируем медленный внешний API.
			//
			// Пока этот запрос выполняется,
			// остальные goroutine должны ждать
			// результат singleflight.
			time.Sleep(100 * time.Millisecond)

			return movie, nil
		},
	}

	cacheMock := &mockMovieCache{
		getFunc: func(
			ctx context.Context,
			id int64,
		) (*model.Movie, bool, error) {

			// Всегда cache miss.
			return nil, false, nil
		},

		setFunc: func(
			ctx context.Context,
			movie *model.Movie,
		) error {
			return nil
		},
	}

	logger := slog.New(
		slog.NewTextHandler(
			io.Discard,
			nil,
		),
	)

	service := NewMovieService(
		provider,
		cacheMock,
		logger,
	)

	var wg sync.WaitGroup

	results := make([]*model.Movie, requests)
	errors := make([]error, requests)

	wg.Add(requests)

	for i := 0; i < requests; i++ {
		i := i

		go func() {
			defer wg.Done()

			results[i], errors[i] = service.GetMovie(
				context.Background(),
				550,
			)
		}()
	}

	wg.Wait()

	// Provider должен быть вызван только один раз.
	if calls := providerCalls.Load(); calls != 1 {
		t.Fatalf(
			"expected provider to be called once, got %d",
			calls,
		)
	}

	// Проверяем, что все запросы получили фильм.
	for i := 0; i < requests; i++ {

		if errors[i] != nil {
			t.Fatalf(
				"request %d returned error: %v",
				i,
				errors[i],
			)
		}

		if results[i] == nil {
			t.Fatalf(
				"request %d returned nil movie",
				i,
			)
		}

		if results[i].ID != movie.ID {
			t.Fatalf(
				"request %d returned movie ID %d, expected %d",
				i,
				results[i].ID,
				movie.ID,
			)
		}
	}
}
