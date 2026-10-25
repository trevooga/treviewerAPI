package service

import (
	"context"
	"errors"
	"log/slog"

	"golang.org/x/sync/singleflight"

	"cinema-api/internal/cache"
	"cinema-api/internal/model"
)

// MovieProvider отвечает за получение фильмов
// из внешнего источника данных.
//
// Сейчас это KinopoiskDev.
// В будущем здесь можно будет использовать другой provider.
type MovieProvider interface {
	GetMovie(
		ctx context.Context,
		id int64,
	) (*model.Movie, error)

	SearchMovies(
		ctx context.Context,
		request model.MovieSearchRequest,
	) (*model.MovieSearchResult, error)
}

// MovieService содержит бизнес-логику работы с фильмами.
//
// Service находится между HTTP handler и внешними
// источниками данных.
//
// Handler не должен знать:
//   - о Redis;
//   - о KinopoiskDev;
//   - о механизме cache stampede protection.
//
// Всё это скрыто внутри Service.
type MovieService struct {
	provider MovieProvider
	cache    cache.MovieCache
	logger   *slog.Logger

	// singleflight предотвращает одновременные одинаковые
	// запросы к внешнему provider при cache miss.
	//
	// Например, если одновременно приходит 100 запросов
	// на фильм 550, а его нет в Redis, только один запрос
	// пойдёт в KinopoiskDev.
	//
	// Остальные 99 будут ждать результат первого запроса.
	requestGroup singleflight.Group
}

// NewMovieService создаёт MovieService.
func NewMovieService(
	provider MovieProvider,
	movieCache cache.MovieCache,
	logger *slog.Logger,
) *MovieService {

	if logger == nil {
		logger = slog.Default()
	}

	return &MovieService{
		provider: provider,
		cache:    movieCache,
		logger:   logger,
	}
}

// GetMovie возвращает фильм по ID.
//
// Алгоритм:
//
//  1. Проверяем Redis.
//  2. Если фильм найден — сразу возвращаем его.
//  3. Если Redis недоступен — логируем ошибку и продолжаем.
//  4. Если фильма нет в Redis — используем singleflight.
//  5. Первый запрос получает фильм у provider.
//  6. Сохраняем фильм в Redis.
//  7. Возвращаем фильм.
//  8. Остальные параллельные запросы получают тот же результат.
func (s *MovieService) GetMovie(
	ctx context.Context,
	id int64,
) (*model.Movie, error) {

	// ---------------------------------------------------------
	// CACHE LOOKUP
	// ---------------------------------------------------------

	if s.cache != nil {
		movie, found, err := s.cache.Get(
			ctx,
			id,
		)

		if err != nil {
			// Ошибка Redis не должна автоматически
			// ломать получение фильма.
			//
			// Redis является cache, а не source of truth.
			s.logger.Error(
				"failed to get movie from cache",
				"movie_id", id,
				"error", err,
			)
		} else if found {
			s.logger.Debug(
				"movie cache hit",
				"movie_id", id,
			)

			return movie, nil
		}
	}

	// ---------------------------------------------------------
	// SINGLEFLIGHT
	// ---------------------------------------------------------

	// Используем ID фильма как ключ singleflight.
	//
	// Все одновременные запросы:
	//
	//   movie:550
	//
	// будут объединены в один запрос к provider.
	result, err, _ := s.requestGroup.Do(
		movieCacheKey(id),
		func() (any, error) {

			// -------------------------------------------------
			// DOUBLE CHECK CACHE
			// -------------------------------------------------
			//
			// Это очень важно.
			//
			// Пока первый goroutine дошёл до singleflight,
			// другой запрос мог уже положить фильм в Redis.
			//
			// Поэтому после входа в singleflight ещё раз
			// проверяем cache.

			if s.cache != nil {
				movie, found, err := s.cache.Get(
					ctx,
					id,
				)

				if err != nil {
					s.logger.Error(
						"failed to get movie from cache",
						"movie_id", id,
						"error", err,
					)
				} else if found {
					s.logger.Debug(
						"movie cache hit after singleflight",
						"movie_id", id,
					)

					return movie, nil
				}
			}

			// -------------------------------------------------
			// PROVIDER
			// -------------------------------------------------

			s.logger.Debug(
				"fetching movie from provider",
				"movie_id", id,
			)

			movie, err := s.provider.GetMovie(
				ctx,
				id,
			)

			if err != nil {
				return nil, err
			}

			if movie == nil {
				return nil, errors.New(
					"movie provider returned nil movie",
				)
			}

			// -------------------------------------------------
			// CACHE SET
			// -------------------------------------------------

			if s.cache != nil {
				if err := s.cache.Set(
					ctx,
					movie,
				); err != nil {

					// Ошибка записи cache не должна
					// превращать успешный запрос фильма
					// в ошибку API.
					//
					// Фильм мы уже успешно получили
					// от provider.
					s.logger.Error(
						"failed to cache movie",
						"movie_id", id,
						"error", err,
					)
				}
			}

			return movie, nil
		},
	)

	if err != nil {
		return nil, err
	}

	movie, ok := result.(*model.Movie)

	if !ok {
		return nil, errors.New(
			"invalid movie result from singleflight",
		)
	}

	return movie, nil
}

// SearchMovies выполняет поиск фильмов.
//
// Пока поиск не кешируем.
//
// Причина в том, что поисковые запросы имеют гораздо
// больше комбинаций:
//
//	query
//	page
//	limit
//	year
//	rating
//	genre
//	country
//	sort
//
// Кеширование поиска мы сделаем отдельно,
// когда определимся с публичным API поиска.
func (s *MovieService) SearchMovies(
	ctx context.Context,
	request model.MovieSearchRequest,
) (*model.MovieSearchResult, error) {

	s.logger.Debug(
		"searching movies",
		"query", request.Query,
		"page", request.Page,
		"limit", request.Limit,
		"year_from", request.YearFrom,
		"year_to", request.YearTo,
		"rating_from", request.RatingFrom,
		"rating_to", request.RatingTo,
		"genres", request.Genres,
		"countries", request.Countries,
		"type", request.Type,
		"sort_field", request.SortField,
		"sort_type", request.SortType,
	)

	result, err := s.provider.SearchMovies(ctx, request)

	if err != nil {
		s.logger.Error(
			"failed to search movies",
			"query", request.Query,
			"page", request.Page,
			"limit", request.Limit,
			"error", err,
		)
		return nil, err
	}

	if result == nil {
		s.logger.Error(
			"movie provider returned nil search result",
			"query", request.Query,
		)
		return nil, errors.New("movie provider returned nil search result")
	}

	s.logger.Debug(
		"movies search succeeded",
		"query", request.Query,
		"total", result.Total,
		"returned", len(result.Docs),
	)

	return result, nil
}

// movieCacheKey возвращает ключ singleflight.
//
// Важно, что это НЕ Redis key.
//
// Redis самостоятельно формирует:
//
//	movie:550
//
// Здесь нам нужен только уникальный ключ
// для singleflight.
func movieCacheKey(id int64) string {
	return "movie:" + string(rune(id))
}
