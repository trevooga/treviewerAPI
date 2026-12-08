package service

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"golang.org/x/sync/singleflight"

	"cinema-api/internal/cache"
	"cinema-api/internal/model"
)

// Параметры подборок фильмов по жанрам.
const (
	// collectionMinYear — нижняя граница года выпуска.
	//
	// Совсем старые фильмы в подборки не попадают.
	collectionMinYear = 1990

	// collectionLimit — размер подборки.
	//
	// По требованиям в каждом жанре должно быть 100 фильмов.
	collectionLimit = 100

	// collectionPageSize — сколько фильмов запрашиваем у provider за раз.
	collectionPageSize = 50
)

// ErrInvalidCollectionGenre возвращается, если запрошенный жанр
// отсутствует в списке поддерживаемых жанров подборок.
var ErrInvalidCollectionGenre = errors.New(
	"invalid collection genre",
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

// posterPaletteProvider — необязательная возможность provider'а строить
// палитру из постера, который уже пришёл в domain-модели фильма.
//
// Благодаря отдельному интерфейсу существующие реализации MovieProvider
// остаются совместимыми: если provider не умеет строить палитру, фильм
// возвращается без неё и старые клиенты ничего не теряют.
type posterPaletteProvider interface {
	PosterPaletteForPoster(
		ctx context.Context,
		poster *model.Poster,
	) (model.MoviePalette, error)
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

			// Валидную палитру отдаём как есть, legacy-фильм без
			// палитры остаётся без неё, а повреждённые цвета
			// заменяются нейтральной копией без повторной обработки
			// постера и без изменения объекта из cache.
			return s.normalizeCachedMovie(movie), nil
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

					return s.normalizeCachedMovie(movie), nil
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
			// PALETTE ENRICHMENT
			// -------------------------------------------------
			//
			// Строим палитру из постера, который provider уже
			// вернул в фильме: отдельного запроса за постером по
			// произвольному URL нет. Обогащение выполняется до
			// cache.Set, поэтому палитра сохраняется вместе с
			// фильмом и на cache hit повторно не вычисляется.
			movie = s.enrichMoviePalette(ctx, movie)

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

	// Если задан жанр подборки, запрос выполняется в специальном
	// режиме: фиксированный жанр, год от 1990 и сортировка по
	// рейтингу Кинопоиска по убыванию.
	//
	// Обычный поиск и каталог при этом не меняются.
	if request.CollectionGenre != "" {
		return s.collectionMovies(
			ctx,
			request.CollectionGenre,
		)
	}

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

// GetMovieCollection возвращает подборку фильмов заданного жанра.
//
// Это удобная обёртка над SearchMovies в режиме подборок.
// Жанр валидируется до обращения к provider.
func (s *MovieService) GetMovieCollection(
	ctx context.Context,
	genre string,
) (*model.MovieSearchResult, error) {

	return s.SearchMovies(
		ctx,
		model.MovieSearchRequest{
			CollectionGenre: genre,
		},
	)
}

// collectionMovies собирает подборку фильмов заданного жанра.
//
// Алгоритм:
//
//  1. Проверяем, что жанр поддерживается.
//  2. Запрашиваем provider постранично.
//  3. Указываем один жанр, год выпуска от collectionMinYear
//     и сортировку по рейтингу Кинопоиска по убыванию.
//  4. Сохраняем порядок provider и убираем дубликаты.
//  5. Останавливаемся, когда набрали collectionLimit фильмов
//     или provider закончил результаты.
func (s *MovieService) collectionMovies(
	ctx context.Context,
	genre string,
) (*model.MovieSearchResult, error) {

	if !isCollectionGenre(genre) {
		return nil, ErrInvalidCollectionGenre
	}

	movies := make(
		[]model.Movie,
		0,
		collectionLimit,
	)

	seen := make(
		map[int64]struct{},
		collectionLimit,
	)

	// Верхняя граница диапазона года — текущий год.
	//
	// KinopoiskDev принимает диапазон "1990-2026".
	// Одиночный "1990" означал бы точное совпадение года,
	// а не "от 1990", поэтому передаём явный диапазон.
	yearTo := time.Now().Year()

	for page := 1; page <= collectionLimit; page++ {
		request := model.MovieSearchRequest{
			Genres: []string{genre},

			YearFrom: collectionMinYear,
			YearTo:   yearTo,

			SortField: "rating.kp",
			SortType:  -1,

			Page:  page,
			Limit: collectionPageSize,
		}

		s.logger.Debug(
			"fetching movie collection page",
			"genre", genre,
			"page", page,
			"limit", collectionPageSize,
		)

		result, err := s.provider.SearchMovies(
			ctx,
			request,
		)

		if err != nil {
			s.logger.Error(
				"failed to fetch movie collection",
				"genre", genre,
				"page", page,
				"error", err,
			)
			return nil, err
		}

		if result == nil {
			s.logger.Error(
				"movie provider returned nil collection result",
				"genre", genre,
				"page", page,
			)
			return nil, errors.New(
				"movie provider returned nil search result",
			)
		}

		for _, movie := range result.Docs {
			if _, ok := seen[movie.ID]; ok {
				continue
			}

			seen[movie.ID] = struct{}{}

			movies = append(movies, movie)

			if len(movies) >= collectionLimit {
				break
			}
		}

		if len(movies) >= collectionLimit {
			break
		}

		// Пустая страница означает, что результаты закончились.
		if len(result.Docs) == 0 {
			break
		}

		// Provider сообщил количество страниц — не ходим дальше последней.
		if result.TotalPages > 0 {
			if page >= result.TotalPages {
				break
			}

			continue
		}

		// Provider сообщил общее количество результатов — прекращаем,
		// когда все они уже собраны.
		if result.Total > 0 && len(movies) >= result.Total {
			break
		}

		// Provider вернул меньше, чем просили, и не сообщил о других
		// страницах — результаты закончились.
		if len(result.Docs) < collectionPageSize {
			break
		}
	}

	return &model.MovieSearchResult{
		Docs:       movies,
		Total:      len(movies),
		Page:       1,
		Limit:      collectionLimit,
		TotalPages: 1,
	}, nil
}

// isCollectionGenre проверяет, что жанр поддерживается в подборках.
func isCollectionGenre(genre string) bool {
	for _, supported := range model.MovieCollectionGenres {
		if supported.Name == genre {
			return true
		}
	}

	return false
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

// normalizeCachedMovie готовит фильм, полученный из cache, к возврату
// клиенту.
//
// Валидная палитра и legacy-фильм без палитры возвращаются без изменений.
// Повреждённые цвета не должны попадать в JSON, поэтому вместо них
// подставляется нейтральная палитра. При этом исходный объект из cache не
// мутируется: возвращается копия, чтобы параллельные читатели не увидели
// подмену, а повторная обработка постера не выполняется.
func (s *MovieService) normalizeCachedMovie(
	movie *model.Movie,
) *model.Movie {

	if movie == nil || movie.Palette == nil {
		return movie
	}

	if err := movie.Palette.Validate(); err != nil {
		s.logger.Warn(
			"omitting malformed movie palette from cache",
			"movie_id", movie.ID,
			"error", err,
		)

		clone := *movie

		neutral := model.NeutralMoviePalette()
		clone.Palette = &neutral

		return &clone
	}

	return movie
}

// enrichMoviePalette добавляет к фильму палитру, вычисленную из уже
// полученного постера.
//
// Если provider не поддерживает построение палитры, фильм возвращается без
// изменений. При ошибке или невалидном результате используется нейтральная
// палитра, поэтому сбой палитры никогда не ломает получение фильма.
func (s *MovieService) enrichMoviePalette(
	ctx context.Context,
	movie *model.Movie,
) *model.Movie {

	if movie == nil {
		return movie
	}

	paletteProvider, ok := s.provider.(posterPaletteProvider)
	if !ok {
		return movie
	}

	palette, err := paletteProvider.PosterPaletteForPoster(
		ctx,
		movie.Poster,
	)

	if err != nil {
		s.logger.Warn(
			"failed to build movie palette from poster",
			"movie_id", movie.ID,
			"error", err,
		)

		palette = model.NeutralMoviePalette()
	} else if err := palette.Validate(); err != nil {
		s.logger.Error(
			"provider returned invalid movie palette",
			"movie_id", movie.ID,
			"error", err,
		)

		palette = model.NeutralMoviePalette()
	}

	movie.Palette = &palette

	return movie
}
