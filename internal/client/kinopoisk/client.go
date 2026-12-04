package kinopoisk

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"cinema-api/internal/model"
)

// Параметры подборок фильмов по жанрам.
const (
	// collectionMinYear — нижняя граница года выпуска.
	//
	// Совсем старые фильмы в подборки не попадают.
	collectionMinYear = 1990

	// collectionDefaultPageSize — размер страницы по умолчанию,
	// если в запросе подборки не задан limit.
	collectionDefaultPageSize = 50
)

// ErrInvalidCollectionGenre возвращается, если запрошенный жанр
// отсутствует в списке поддерживаемых жанров подборок.
var ErrInvalidCollectionGenre = errors.New(
	"invalid collection genre",
)

// Client — HTTP-клиент для работы с KinopoiskDev.
//
// Client отвечает только за:
//   - формирование HTTP-запросов;
//   - авторизацию в KinopoiskDev;
//   - получение ответа;
//   - декодирование DTO;
//   - преобразование DTO во внутренние модели.
//
// Бизнес-логика приложения здесь находиться не должна.
type Client struct {
	httpClient *http.Client
	baseURL    string
	apiKey     string
}

// NewClient создаёт новый клиент KinopoiskDev.
func NewClient(
	httpClient *http.Client,
	baseURL string,
	apiKey string,
) *Client {
	return &Client{
		httpClient: httpClient,
		baseURL:    baseURL,
		apiKey:     apiKey,
	}
}

// -----------------------------------------------------------------------------
// KinopoiskDev DTO
// -----------------------------------------------------------------------------

// kinopoiskMovie — DTO фильма в формате KinopoiskDev.
//
// DTO специально отделён от model.Movie.
// Это позволяет менять нашу domain-модель независимо
// от структуры внешнего API.
type kinopoiskMovie struct {
	ID               int64  `json:"id"`
	Name             string `json:"name"`
	AlternativeName  string `json:"alternativeName"`
	Year             int    `json:"year"`
	Description      string `json:"description"`
	ShortDescription string `json:"shortDescription"`

	Type     string `json:"type"`
	IsSeries bool   `json:"isSeries"`

	MovieLength       int `json:"movieLength"`
	SeriesLength      int `json:"seriesLength"`
	TotalSeriesLength int `json:"totalSeriesLength"`

	AgeRating int `json:"ageRating"`

	Rating kinopoiskRating `json:"rating"`
	Votes  kinopoiskVotes  `json:"votes"`

	Poster   *kinopoiskImage `json:"poster"`
	Backdrop *kinopoiskImage `json:"backdrop"`

	Genres    []kinopoiskNamedEntity `json:"genres"`
	Countries []kinopoiskNamedEntity `json:"countries"`

	Persons []kinopoiskPerson `json:"persons"`
}

// kinopoiskRating — рейтинг фильма в формате KinopoiskDev.
type kinopoiskRating struct {
	KP                 float64 `json:"kp"`
	IMDB               float64 `json:"imdb"`
	TMDB               float64 `json:"tmdb"`
	FilmCritics        float64 `json:"filmCritics"`
	RussianFilmCritics float64 `json:"russianFilmCritics"`
}

// kinopoiskVotes — количество голосов в формате KinopoiskDev.
type kinopoiskVotes struct {
	KP                 int64 `json:"kp"`
	IMDB               int64 `json:"imdb"`
	TMDB               int64 `json:"tmdb"`
	FilmCritics        int64 `json:"filmCritics"`
	RussianFilmCritics int64 `json:"russianFilmCritics"`
}

// kinopoiskImage представляет poster/backdrop.
type kinopoiskImage struct {
	URL        string `json:"url"`
	PreviewURL string `json:"previewUrl"`
}

// kinopoiskNamedEntity представляет жанр или страну.
type kinopoiskNamedEntity struct {
	Name string `json:"name"`
}

// kinopoiskPerson представляет человека,
// связанного с фильмом.
type kinopoiskPerson struct {
	ID         int64               `json:"id"`
	Name       string              `json:"name"`
	EnName     string              `json:"enName"`
	Photo      string              `json:"photo"`
	Profession FlexibleStringSlice `json:"profession"`
}

type FlexibleStringSlice []string

// kinopoiskMovieSearch представляет ответ KinopoiskDev
// на запрос поиска фильмов.
type kinopoiskMovieSearch struct {
	Docs []kinopoiskMovie `json:"docs"`

	Total int `json:"total"`
	Limit int `json:"limit"`
	Page  int `json:"page"`
	Pages int `json:"pages"`
}

// -----------------------------------------------------------------------------
// GetMovie
// -----------------------------------------------------------------------------

// GetMovie получает фильм по его Kinopoisk ID.
func (c *Client) GetMovie(
	ctx context.Context,
	id int64,
) (*model.Movie, error) {

	reqURL := fmt.Sprintf(
		"%s/v1.4/movie/%d",
		c.baseURL,
		id,
	)

	req, err := http.NewRequestWithContext(
		ctx,
		http.MethodGet,
		reqURL,
		nil,
	)

	if err != nil {
		return nil, fmt.Errorf(
			"create kinopoisk request: %w",
			err,
		)
	}

	c.setHeaders(req)

	resp, err := c.httpClient.Do(req)

	if err != nil {
		return nil, fmt.Errorf(
			"execute kinopoisk request: %w",
			err,
		)
	}

	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, &Error{
			StatusCode: resp.StatusCode,
			Message:    "KinopoiskDev returned an unsuccessful response",
		}
	}

	var dto kinopoiskMovie

	if err := json.NewDecoder(resp.Body).Decode(&dto); err != nil {
		return nil, fmt.Errorf(
			"decode kinopoisk response: %w",
			err,
		)
	}

	return mapMovie(dto), nil
}

// SearchMovies выполняет поиск фильмов через KinopoiskDev.
//
// В зависимости от параметров используется:
//   - /v1.4/movie/search — полнотекстовый поиск;
//   - /v1.4/movie — поиск с фильтрами.
func (c *Client) SearchMovies(
	ctx context.Context,
	request model.MovieSearchRequest,
) (*model.MovieSearchResult, error) {

	// Режим подборки задаётся отдельным полем CollectionGenre.
	// В нём используются только фиксированные параметры подборки,
	// поэтому обычный поиск и каталог остаются без изменений.
	if request.CollectionGenre != "" {
		collectionRequest, err := normalizeCollectionRequest(request)
		if err != nil {
			return nil, err
		}

		request = collectionRequest
	}

	params := url.Values{}

	params.Set(
		"page",
		strconv.Itoa(request.Page),
	)

	params.Set(
		"limit",
		strconv.Itoa(request.Limit),
	)

	// -------------------------------------------------------------------------
	// Определяем endpoint.
	// -------------------------------------------------------------------------

	endpoint := "/v1.4/movie"

	// Если есть текстовый запрос и нет дополнительных фильтров,
	// используем специализированный endpoint поиска.
	if request.Query != "" &&
		request.YearFrom == 0 &&
		request.YearTo == 0 &&
		request.RatingFrom == 0 &&
		request.RatingTo == 0 &&
		len(request.Genres) == 0 &&
		len(request.Countries) == 0 &&
		request.Type == "" &&
		request.SortField == "" {

		endpoint = "/v1.4/movie/search"

		params.Set(
			"query",
			request.Query,
		)
	} else if request.Query != "" {
		// Если одновременно есть query и фильтры,
		// добавляем query в общий фильтр.
		//
		// В дальнейшем при необходимости можно перейти
		// на более сложную схему полнотекстового поиска.
		params.Set(
			"query",
			request.Query,
		)
	}

	// -------------------------------------------------------------------------
	// Фильтр по году.
	// -------------------------------------------------------------------------

	if request.YearFrom > 0 && request.YearTo > 0 {
		params.Set(
			"year",
			fmt.Sprintf(
				"%d-%d",
				request.YearFrom,
				request.YearTo,
			),
		)
	} else if request.YearFrom > 0 {
		params.Set(
			"year",
			strconv.Itoa(request.YearFrom),
		)
	} else if request.YearTo > 0 {
		params.Set(
			"year",
			strconv.Itoa(request.YearTo),
		)
	}

	// -------------------------------------------------------------------------
	// Фильтр по рейтингу Kinopoisk.
	// -------------------------------------------------------------------------

	if request.RatingFrom > 0 && request.RatingTo > 0 {
		params.Set(
			"rating.kp",
			fmt.Sprintf(
				"%g-%g",
				request.RatingFrom,
				request.RatingTo,
			),
		)
	} else if request.RatingFrom > 0 {
		params.Set(
			"rating.kp",
			fmt.Sprintf(
				"%g-10",
				request.RatingFrom,
			),
		)
	} else if request.RatingTo > 0 {
		params.Set(
			"rating.kp",
			fmt.Sprintf(
				"0-%g",
				request.RatingTo,
			),
		)
	}

	// -------------------------------------------------------------------------
	// Тип фильма.
	// -------------------------------------------------------------------------

	if request.Type != "" {
		params.Set(
			"type",
			request.Type,
		)
	}

	// -------------------------------------------------------------------------
	// Жанры.
	// -------------------------------------------------------------------------

	for _, genre := range request.Genres {
		genre = strings.TrimSpace(genre)

		if genre == "" {
			continue
		}

		params.Add(
			"genres.name",
			genre,
		)
	}

	// -------------------------------------------------------------------------
	// Страны.
	// -------------------------------------------------------------------------

	for _, country := range request.Countries {
		country = strings.TrimSpace(country)

		if country == "" {
			continue
		}

		params.Add(
			"countries.name",
			country,
		)
	}

	// -------------------------------------------------------------------------
	// Сортировка.
	// -------------------------------------------------------------------------

	if request.SortField != "" {
		params.Set(
			"sortField",
			request.SortField,
		)

		params.Set(
			"sortType",
			strconv.Itoa(request.SortType),
		)
	}

	// -------------------------------------------------------------------------
	// Формируем URL.
	// -------------------------------------------------------------------------

	reqURL := fmt.Sprintf(
		"%s%s?%s",
		c.baseURL,
		endpoint,
		params.Encode(),
	)

	req, err := http.NewRequestWithContext(
		ctx,
		http.MethodGet,
		reqURL,
		nil,
	)

	if err != nil {
		return nil, fmt.Errorf(
			"create kinopoisk search request: %w",
			err,
		)
	}

	c.setHeaders(req)

	resp, err := c.httpClient.Do(req)

	if err != nil {
		return nil, fmt.Errorf(
			"execute kinopoisk search request: %w",
			err,
		)
	}

	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, &Error{
			StatusCode: resp.StatusCode,
			Message:    "KinopoiskDev returned an unsuccessful response",
		}
	}

	var dto kinopoiskMovieSearch

	if err := json.NewDecoder(resp.Body).Decode(&dto); err != nil {
		return nil, fmt.Errorf(
			"decode kinopoisk search response: %w",
			err,
		)
	}

	result := &model.MovieSearchResult{
		Docs:       make([]model.Movie, 0, len(dto.Docs)),
		Total:      dto.Total,
		Page:       dto.Page,
		Limit:      dto.Limit,
		TotalPages: dto.Pages,
	}

	for _, movie := range dto.Docs {
		result.Docs = append(
			result.Docs,
			*mapMovie(movie),
		)
	}

	return result, nil
}

// normalizeCollectionRequest приводит запрос подборки к параметрам,
// которые ожидает KinopoiskDev:
//
//   - ровно один жанр;
//   - год выпуска от 1990 до текущего года включительно;
//   - сортировка по рейтингу Кинопоиска по убыванию.
//
// Остальные поля обычного поиска игнорируются, чтобы подборка
// не зависела от случайно переданных фильтров.
func normalizeCollectionRequest(
	request model.MovieSearchRequest,
) (model.MovieSearchRequest, error) {

	genre := strings.TrimSpace(request.CollectionGenre)

	if !isCollectionGenre(genre) {
		return request, fmt.Errorf(
			"%w: %q",
			ErrInvalidCollectionGenre,
			genre,
		)
	}

	if request.Page < 1 {
		request.Page = 1
	}

	if request.Limit < 1 {
		request.Limit = collectionDefaultPageSize
	}

	request.Query = ""
	request.Genres = []string{genre}
	request.Countries = nil
	request.Type = ""

	request.RatingFrom = 0
	request.RatingTo = 0

	request.YearFrom = collectionMinYear
	request.YearTo = time.Now().Year()

	request.SortField = "rating.kp"
	request.SortType = -1

	request.CollectionGenre = genre

	return request, nil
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

// -----------------------------------------------------------------------------
// HTTP helpers
// -----------------------------------------------------------------------------

// setHeaders устанавливает общие HTTP-заголовки
// для запросов к KinopoiskDev.
func (c *Client) setHeaders(req *http.Request) {
	req.Header.Set(
		"X-API-KEY",
		c.apiKey,
	)

	req.Header.Set(
		"Accept",
		"application/json",
	)
}

// -----------------------------------------------------------------------------
// Mapping
// -----------------------------------------------------------------------------

// mapMovie преобразует DTO KinopoiskDev
// в нашу внутреннюю domain-модель.
func mapMovie(dto kinopoiskMovie) *model.Movie {
	movie := &model.Movie{
		ID:               dto.ID,
		Name:             dto.Name,
		AlternativeName:  dto.AlternativeName,
		Year:             dto.Year,
		Description:      dto.Description,
		ShortDescription: dto.ShortDescription,

		Type:     dto.Type,
		IsSeries: dto.IsSeries,

		MovieLength:       dto.MovieLength,
		SeriesLength:      dto.SeriesLength,
		TotalSeriesLength: dto.TotalSeriesLength,

		AgeRating: dto.AgeRating,

		Rating: model.MovieRating{
			KP:      dto.Rating.KP,
			IMDB:    dto.Rating.IMDB,
			TMDB:    dto.Rating.TMDB,
			Film:    dto.Rating.FilmCritics,
			Russian: dto.Rating.RussianFilmCritics,
		},

		Votes: model.MovieVotes{
			KP:   dto.Votes.KP,
			IMDB: dto.Votes.IMDB,
			TMDB: dto.Votes.TMDB,
		},
	}

	// Poster.
	if dto.Poster != nil {
		movie.Poster = &model.Poster{
			URL:        dto.Poster.URL,
			PreviewURL: dto.Poster.PreviewURL,
		}
	}

	// Backdrop.
	if dto.Backdrop != nil {
		movie.Backdrop = &model.Backdrop{
			URL:        dto.Backdrop.URL,
			PreviewURL: dto.Backdrop.PreviewURL,
		}
	}

	// Genres.
	if len(dto.Genres) > 0 {
		movie.Genres = make(
			[]model.Genre,
			0,
			len(dto.Genres),
		)

		for _, genre := range dto.Genres {
			movie.Genres = append(
				movie.Genres,
				model.Genre{
					Name: genre.Name,
				},
			)
		}
	}

	// Countries.
	if len(dto.Countries) > 0 {
		movie.Countries = make(
			[]model.Country,
			0,
			len(dto.Countries),
		)

		for _, country := range dto.Countries {
			movie.Countries = append(
				movie.Countries,
				model.Country{
					Name: country.Name,
				},
			)
		}
	}

	// Persons.
	if len(dto.Persons) > 0 {
		movie.Persons = make(
			[]model.Person,
			0,
			len(dto.Persons),
		)

		for _, person := range dto.Persons {
			movie.Persons = append(
				movie.Persons,
				model.Person{
					ID:         person.ID,
					Name:       person.Name,
					EnName:     person.EnName,
					Photo:      person.Photo,
					Profession: person.Profession,
				},
			)
		}
	}

	return movie
}

func (s *FlexibleStringSlice) UnmarshalJSON(
	data []byte,
) error {

	// null → пустой список.
	if string(data) == "null" {
		*s = nil
		return nil
	}

	// Сначала пробуем массив строк.
	var values []string

	if err := json.Unmarshal(data, &values); err == nil {
		*s = values
		return nil
	}

	// Если массивом не является,
	// пробуем обычную строку.
	var value string

	if err := json.Unmarshal(data, &value); err == nil {
		*s = []string{value}
		return nil
	}

	return fmt.Errorf(
		"expected string or []string, got %s",
		string(data),
	)
}
