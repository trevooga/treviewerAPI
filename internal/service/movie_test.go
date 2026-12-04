package service

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"cinema-api/internal/client/kinopoisk"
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

// -----------------------------------------------------------------------------
// Подборки фильмов по жанрам.
// -----------------------------------------------------------------------------

// newCollectionTestService собирает MovieService с указанным provider.
//
// Для тестов подборок cache не нужен: результаты поиска не кешируются.
func newCollectionTestService(
	provider MovieProvider,
) *MovieService {
	logger := slog.New(
		slog.NewTextHandler(
			io.Discard,
			nil,
		),
	)

	return NewMovieService(
		provider,
		nil,
		logger,
	)
}

func TestMovieServiceGetMovieCollectionRejectsInvalidGenre(t *testing.T) {
	var providerCalls atomic.Int32

	provider := &mockMovieProvider{
		searchMovieFunc: func(
			ctx context.Context,
			request model.MovieSearchRequest,
		) (*model.MovieSearchResult, error) {
			providerCalls.Add(1)

			return nil, errors.New(
				"provider must not be called for invalid genre",
			)
		},
	}

	service := newCollectionTestService(provider)

	invalidGenres := []string{
		"подкаст",
		"Боевик",
		"боевик ",
		" драма",
		"драма,комедия",
		"триллеры",
	}

	for _, genre := range invalidGenres {
		_, err := service.GetMovieCollection(
			context.Background(),
			genre,
		)

		if !errors.Is(err, ErrInvalidCollectionGenre) {
			t.Fatalf(
				"genre %q: expected ErrInvalidCollectionGenre, got %v",
				genre,
				err,
			)
		}
	}

	// Невалидный жанр должен отсекаться до обращения к provider.
	if calls := providerCalls.Load(); calls != 0 {
		t.Fatalf(
			"expected no provider calls, got %d",
			calls,
		)
	}
}

func TestMovieServiceGetMovieCollectionSupportsEveryGenre(t *testing.T) {
	for _, genre := range model.MovieCollectionGenres {
		genre := genre

		var got model.MovieSearchRequest

		provider := &mockMovieProvider{
			searchMovieFunc: func(
				ctx context.Context,
				request model.MovieSearchRequest,
			) (*model.MovieSearchResult, error) {
				got = request

				return &model.MovieSearchResult{}, nil
			},
		}

		service := newCollectionTestService(provider)

		if _, err := service.GetMovieCollection(
			context.Background(),
			genre.Name,
		); err != nil {
			t.Fatalf(
				"genre %q: unexpected error: %v",
				genre.Name,
				err,
			)
		}

		if len(got.Genres) != 1 || got.Genres[0] != genre.Name {
			t.Fatalf(
				"genre %q: expected request genre %q, got %v",
				genre.Name,
				genre.Name,
				got.Genres,
			)
		}
	}
}

func TestMovieServiceGetMovieCollectionRequestParams(t *testing.T) {
	var requests []model.MovieSearchRequest

	provider := &mockMovieProvider{
		searchMovieFunc: func(
			ctx context.Context,
			request model.MovieSearchRequest,
		) (*model.MovieSearchResult, error) {
			requests = append(requests, request)

			return &model.MovieSearchResult{
				Docs: []model.Movie{
					{ID: 1, Name: "Драма"},
				},
			}, nil
		},
	}

	service := newCollectionTestService(provider)

	yearTo := time.Now().Year()

	result, err := service.GetMovieCollection(
		context.Background(),
		"драма",
	)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(requests) != 1 {
		t.Fatalf(
			"expected 1 provider request, got %d",
			len(requests),
		)
	}

	got := requests[0]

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

	if got.YearTo != yearTo {
		t.Fatalf(
			"expected year_to %d, got %d",
			yearTo,
			got.YearTo,
		)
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

	if result == nil {
		t.Fatal("expected result, got nil")
	}

	if result.Total != 1 || len(result.Docs) != 1 {
		t.Fatalf(
			"expected 1 movie, got total %d, docs %d",
			result.Total,
			len(result.Docs),
		)
	}

	if result.Page != 1 || result.Limit != collectionLimit {
		t.Fatalf(
			"expected result page 1 limit %d, got %d, %d",
			collectionLimit,
			result.Page,
			result.Limit,
		)
	}

	if result.TotalPages != 1 {
		t.Fatalf(
			"expected 1 result page, got %d",
			result.TotalPages,
		)
	}
}

func TestMovieServiceGetMovieCollectionPaginatesTo100(t *testing.T) {
	var calls atomic.Int32

	provider := &mockMovieProvider{
		searchMovieFunc: func(
			ctx context.Context,
			request model.MovieSearchRequest,
		) (*model.MovieSearchResult, error) {
			calls.Add(1)

			start := int64(
				(request.Page-1)*collectionPageSize + 1,
			)
			end := int64(
				request.Page * collectionPageSize,
			)

			docs := make(
				[]model.Movie,
				0,
				collectionPageSize,
			)

			for id := start; id <= end; id++ {
				docs = append(
					docs,
					model.Movie{ID: id},
				)
			}

			return &model.MovieSearchResult{
				Docs:       docs,
				Total:      1000,
				Page:       request.Page,
				Limit:      collectionPageSize,
				TotalPages: 20,
			}, nil
		},
	}

	service := newCollectionTestService(provider)

	result, err := service.GetMovieCollection(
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

	if got := calls.Load(); got != 2 {
		t.Fatalf(
			"expected 2 provider calls, got %d",
			got,
		)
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

func TestMovieServiceGetMovieCollectionPreservesOrderAndDeduplicates(
	t *testing.T,
) {
	provider := &mockMovieProvider{
		searchMovieFunc: func(
			ctx context.Context,
			request model.MovieSearchRequest,
		) (*model.MovieSearchResult, error) {
			switch request.Page {
			case 1:
				return &model.MovieSearchResult{
					Docs: []model.Movie{
						{ID: 30, Rating: model.MovieRating{KP: 9.5}},
						{ID: 20, Rating: model.MovieRating{KP: 9.0}},
						{ID: 10, Rating: model.MovieRating{KP: 8.5}},
					},
					TotalPages: 2,
				}, nil

			case 2:
				return &model.MovieSearchResult{
					Docs: []model.Movie{
						// Дубликат первого запроса.
						{ID: 10, Rating: model.MovieRating{KP: 8.5}},
						{ID: 5, Rating: model.MovieRating{KP: 8.0}},
						{ID: 1, Rating: model.MovieRating{KP: 7.5}},
					},
					TotalPages: 2,
				}, nil

			default:
				t.Fatalf(
					"unexpected page: %d",
					request.Page,
				)

				return nil, nil
			}
		},
	}

	service := newCollectionTestService(provider)

	result, err := service.GetMovieCollection(
		context.Background(),
		"драма",
	)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	wantIDs := []int64{30, 20, 10, 5, 1}

	if len(result.Docs) != len(wantIDs) {
		t.Fatalf(
			"expected %d movies, got %d",
			len(wantIDs),
			len(result.Docs),
		)
	}

	for i, wantID := range wantIDs {
		if result.Docs[i].ID != wantID {
			t.Fatalf(
				"movie %d: expected ID %d, got %d",
				i,
				wantID,
				result.Docs[i].ID,
			)
		}
	}
}

func TestMovieServiceGetMovieCollectionStopsWhenProviderExhausted(
	t *testing.T,
) {
	var calls atomic.Int32

	provider := &mockMovieProvider{
		searchMovieFunc: func(
			ctx context.Context,
			request model.MovieSearchRequest,
		) (*model.MovieSearchResult, error) {
			calls.Add(1)

			docs := make(
				[]model.Movie,
				0,
				7,
			)

			for id := int64(1); id <= 7; id++ {
				docs = append(
					docs,
					model.Movie{ID: id},
				)
			}

			return &model.MovieSearchResult{
				Docs:       docs,
				Total:      7,
				Page:       request.Page,
				Limit:      collectionPageSize,
				TotalPages: 0,
			}, nil
		},
	}

	service := newCollectionTestService(provider)

	result, err := service.GetMovieCollection(
		context.Background(),
		"драма",
	)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Если подходящих фильмов меньше 100, отдаём только доступные
	// и не добиваем подборку пустыми/чужими фильмами.
	if len(result.Docs) != 7 {
		t.Fatalf(
			"expected 7 movies, got %d",
			len(result.Docs),
		)
	}

	if result.Total != 7 {
		t.Fatalf(
			"expected total 7, got %d",
			result.Total,
		)
	}

	if got := calls.Load(); got != 1 {
		t.Fatalf(
			"expected 1 provider call, got %d",
			got,
		)
	}
}

func TestMovieServiceGetMovieCollectionStopsAtLastPage(t *testing.T) {
	var calls atomic.Int32

	provider := &mockMovieProvider{
		searchMovieFunc: func(
			ctx context.Context,
			request model.MovieSearchRequest,
		) (*model.MovieSearchResult, error) {
			calls.Add(1)

			docs := make(
				[]model.Movie,
				0,
				collectionPageSize,
			)

			for id := int64(1); id <= collectionPageSize; id++ {
				docs = append(
					docs,
					model.Movie{ID: id},
				)
			}

			return &model.MovieSearchResult{
				Docs:       docs,
				Total:      collectionPageSize,
				Page:       request.Page,
				Limit:      collectionPageSize,
				TotalPages: 1,
			}, nil
		},
	}

	service := newCollectionTestService(provider)

	result, err := service.GetMovieCollection(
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

	if got := calls.Load(); got != 1 {
		t.Fatalf(
			"expected 1 provider call, got %d",
			got,
		)
	}
}

func TestMovieServiceGetMovieCollectionEmpty(t *testing.T) {
	var calls atomic.Int32

	provider := &mockMovieProvider{
		searchMovieFunc: func(
			ctx context.Context,
			request model.MovieSearchRequest,
		) (*model.MovieSearchResult, error) {
			calls.Add(1)

			return &model.MovieSearchResult{}, nil
		},
	}

	service := newCollectionTestService(provider)

	result, err := service.GetMovieCollection(
		context.Background(),
		"драма",
	)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if result == nil {
		t.Fatal("expected result, got nil")
	}

	if len(result.Docs) != 0 || result.Total != 0 {
		t.Fatalf(
			"expected empty collection, got total %d, docs %d",
			result.Total,
			len(result.Docs),
		)
	}

	if got := calls.Load(); got != 1 {
		t.Fatalf(
			"expected 1 provider call, got %d",
			got,
		)
	}
}

func TestMovieServiceGetMovieCollectionProviderError(t *testing.T) {
	expectedErr := errors.New("provider error")

	provider := &mockMovieProvider{
		searchMovieFunc: func(
			ctx context.Context,
			request model.MovieSearchRequest,
		) (*model.MovieSearchResult, error) {
			return nil, expectedErr
		},
	}

	service := newCollectionTestService(provider)

	result, err := service.GetMovieCollection(
		context.Background(),
		"драма",
	)

	if !errors.Is(err, expectedErr) {
		t.Fatalf(
			"expected error %v, got %v",
			expectedErr,
			err,
		)
	}

	if result != nil {
		t.Fatalf(
			"expected nil result, got %+v",
			result,
		)
	}
}

func TestMovieServiceGetMovieCollectionNilResult(t *testing.T) {
	provider := &mockMovieProvider{
		searchMovieFunc: func(
			ctx context.Context,
			request model.MovieSearchRequest,
		) (*model.MovieSearchResult, error) {
			return nil, nil
		},
	}

	service := newCollectionTestService(provider)

	result, err := service.GetMovieCollection(
		context.Background(),
		"драма",
	)

	if err == nil {
		t.Fatal("expected error for nil provider result")
	}

	if result != nil {
		t.Fatalf(
			"expected nil result, got %+v",
			result,
		)
	}
}

func TestMovieServiceSearchMoviesWithoutCollectionGenre(t *testing.T) {
	wantRequest := model.MovieSearchRequest{
		Query:      "матрица",
		Page:       2,
		Limit:      20,
		YearFrom:   1999,
		YearTo:     2000,
		RatingFrom: 7.5,
		Genres:     []string{"фантастика"},
		Countries:  []string{"США"},
		Type:       "movie",
		SortField:  "rating.kp",
		SortType:   -1,
	}

	wantResult := &model.MovieSearchResult{
		Docs: []model.Movie{
			{ID: 1, Name: "Матрица"},
		},
		Total:      1,
		Page:       2,
		Limit:      20,
		TotalPages: 1,
	}

	var gotRequest model.MovieSearchRequest

	provider := &mockMovieProvider{
		searchMovieFunc: func(
			ctx context.Context,
			request model.MovieSearchRequest,
		) (*model.MovieSearchResult, error) {
			gotRequest = request

			return wantResult, nil
		},
	}

	service := newCollectionTestService(provider)

	result, err := service.SearchMovies(
		context.Background(),
		wantRequest,
	)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if !reflect.DeepEqual(gotRequest, wantRequest) {
		t.Fatalf(
			"ordinary search request changed:\nwant: %+v\ngot:  %+v",
			wantRequest,
			gotRequest,
		)
	}

	if !reflect.DeepEqual(result, wantResult) {
		t.Fatalf(
			"unexpected search result:\nwant: %+v\ngot:  %+v",
			wantResult,
			result,
		)
	}
}

// TestMovieServiceGetMovieCollectionHTTPFixture проверяет полный путь
// service → HTTP client → KinopoiskDev-совместимый сервер.
//
// Fixture контролирует фильтры запроса и отдаёт страницы в порядке
// убывания рейтинга, что позволяет проверить пагинацию, порядок,
// минимальный год и ограничение в 100 фильмов.
func TestMovieServiceGetMovieCollectionHTTPFixture(t *testing.T) {
	const totalMovies = 100

	nowYear := time.Now().Year()

	var requests atomic.Int32

	server := httptest.NewServer(
		http.HandlerFunc(
			func(w http.ResponseWriter, r *http.Request) {
				requests.Add(1)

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

				if got := query.Get("genres.name"); got != "драма" {
					t.Errorf(
						"expected genre драма, got %q",
						got,
					)
				}

				wantYear := fmt.Sprintf(
					"%d-%d",
					collectionMinYear,
					nowYear,
				)

				if got := query.Get("year"); got != wantYear {
					t.Errorf(
						"expected year %q, got %q",
						wantYear,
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

				page, err := strconv.Atoi(
					query.Get("page"),
				)

				if err != nil || page < 1 {
					t.Errorf(
						"invalid page %q",
						query.Get("page"),
					)
					page = 1
				}

				limit, err := strconv.Atoi(
					query.Get("limit"),
				)

				if err != nil || limit != collectionPageSize {
					t.Errorf(
						"expected limit %d, got %q",
						collectionPageSize,
						query.Get("limit"),
					)
					limit = collectionPageSize
				}

				start := (page - 1) * limit

				docs := make(
					[]string,
					0,
					limit,
				)

				for i := 0; i < limit && start+i < totalMovies; i++ {
					index := start + i
					id := index + 1

					// Рейтинг строго убывает от страницы к странице.
					rating := 10.0 - float64(index)*0.05

					year := collectionMinYear + index%30

					docs = append(
						docs,
						fmt.Sprintf(
							`{"id":%d,"name":"Фильм %d","year":%d,"rating":{"kp":%.2f},"genres":[{"name":"драма"}]}`,
							id,
							id,
							year,
							rating,
						),
					)
				}

				w.Header().Set(
					"Content-Type",
					"application/json",
				)

				_, _ = fmt.Fprintf(
					w,
					`{"docs":[%s],"total":%d,"limit":%d,"page":%d,"pages":2}`,
					strings.Join(docs, ","),
					totalMovies,
					limit,
					page,
				)
			},
		),
	)
	defer server.Close()

	client := kinopoisk.NewClient(
		server.Client(),
		server.URL,
		"test-api-key",
	)

	service := newCollectionTestService(client)

	// Невалидный жанр не должен доходить до HTTP provider.
	if _, err := service.GetMovieCollection(
		context.Background(),
		"подкаст",
	); !errors.Is(err, ErrInvalidCollectionGenre) {
		t.Fatalf(
			"expected ErrInvalidCollectionGenre, got %v",
			err,
		)
	}

	if got := requests.Load(); got != 0 {
		t.Fatalf(
			"expected no HTTP requests for invalid genre, got %d",
			got,
		)
	}

	result, err := service.GetMovieCollection(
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

	// Две страницы по collectionPageSize.
	if got := requests.Load(); got != 2 {
		t.Fatalf(
			"expected 2 HTTP requests, got %d",
			got,
		)
	}

	for i, movie := range result.Docs {
		if movie.ID != int64(i+1) {
			t.Fatalf(
				"movie %d: expected provider order ID %d, got %d",
				i,
				i+1,
				movie.ID,
			)
		}

		if movie.Year < collectionMinYear {
			t.Fatalf(
				"movie %d: year %d is before %d",
				i,
				movie.Year,
				collectionMinYear,
			)
		}

		foundGenre := false

		for _, genre := range movie.Genres {
			if genre.Name == "драма" {
				foundGenre = true
				break
			}
		}

		if !foundGenre {
			t.Fatalf(
				"movie %d: expected genre драма, got %v",
				i,
				movie.Genres,
			)
		}

		if i > 0 &&
			movie.Rating.KP > result.Docs[i-1].Rating.KP {

			t.Fatalf(
				"movie %d: rating %.2f is greater than previous %.2f",
				i,
				movie.Rating.KP,
				result.Docs[i-1].Rating.KP,
			)
		}
	}
}
