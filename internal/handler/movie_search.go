package handler

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"cinema-api/internal/client/kinopoisk"
	"cinema-api/internal/middleware"
	"cinema-api/internal/model"
	"cinema-api/internal/response"
)

// Значения поиска по умолчанию.
const (
	defaultSearchPage  = 1
	defaultSearchLimit = 20

	// Ограничиваем размер страницы нашего API.
	//
	// Даже если KinopoiskDev позволяет больше,
	// клиент нашего API не должен получать огромные ответы.
	maxSearchLimit = 50
)

// SearchMovies выполняет поиск фильмов.
//
// GET /api/v1/movies/search
//
// Поддерживаемые параметры:
//
//	query
//	page
//	limit
//	year_from
//	year_to
//	rating_from
//	rating_to
//	type
//	genre
//	country
//	sort
//
// Примеры:
//
//	/api/v1/movies/search?query=interstellar
//
//	/api/v1/movies/search?query=interstellar&page=1&limit=20
//
//	/api/v1/movies/search?year_from=2010&year_to=2020
//
//	/api/v1/movies/search?rating_from=7.5&sort=rating_desc
//
//	/api/v1/movies/search?genre=драма&genre=триллер
//
//	/api/v1/movies/search?country=США&country=Великобритания
func (h *MovieHandler) SearchMovies(c *gin.Context) {
	requestID := middleware.GetRequestID(c)

	// -------------------------------------------------------------------------
	// Query
	// -------------------------------------------------------------------------

	query := strings.TrimSpace(
		c.Query("query"),
	)

	// query необязателен.
	//
	// Например:
	//
	// /movies/search?year_from=2020
	//
	// является валидным запросом.

	// -------------------------------------------------------------------------
	// Page
	// -------------------------------------------------------------------------

	page, err := parsePositiveInt(
		c.Query("page"),
		defaultSearchPage,
	)

	if err != nil {
		response.ErrorResponseJSON(
			c,
			http.StatusBadRequest,
			"INVALID_PAGE",
			"page must be a positive integer",
			requestID,
		)
		return
	}

	// -------------------------------------------------------------------------
	// Limit
	// -------------------------------------------------------------------------

	limit, err := parsePositiveInt(
		c.Query("limit"),
		defaultSearchLimit,
	)

	if err != nil {
		response.ErrorResponseJSON(
			c,
			http.StatusBadRequest,
			"INVALID_LIMIT",
			"limit must be a positive integer",
			requestID,
		)
		return
	}

	if limit > maxSearchLimit {
		response.ErrorResponseJSON(
			c,
			http.StatusBadRequest,
			"INVALID_LIMIT",
			"limit must be between 1 and 50",
			requestID,
		)
		return
	}

	// -------------------------------------------------------------------------
	// Year
	// -------------------------------------------------------------------------

	yearFrom, err := parseOptionalInt(
		c.Query("year_from"),
	)

	if err != nil {
		response.ErrorResponseJSON(
			c,
			http.StatusBadRequest,
			"INVALID_YEAR_FROM",
			"year_from must be an integer",
			requestID,
		)
		return
	}

	yearTo, err := parseOptionalInt(
		c.Query("year_to"),
	)

	if err != nil {
		response.ErrorResponseJSON(
			c,
			http.StatusBadRequest,
			"INVALID_YEAR_TO",
			"year_to must be an integer",
			requestID,
		)
		return
	}

	if yearFrom < 0 || yearTo < 0 {
		response.ErrorResponseJSON(
			c,
			http.StatusBadRequest,
			"INVALID_YEAR",
			"year must be greater than or equal to 0",
			requestID,
		)
		return
	}

	if yearFrom > 0 &&
		yearTo > 0 &&
		yearFrom > yearTo {

		response.ErrorResponseJSON(
			c,
			http.StatusBadRequest,
			"INVALID_YEAR_RANGE",
			"year_from cannot be greater than year_to",
			requestID,
		)
		return
	}

	// -------------------------------------------------------------------------
	// Rating
	// -------------------------------------------------------------------------

	ratingFrom, err := parseOptionalFloat(
		c.Query("rating_from"),
	)

	if err != nil {
		response.ErrorResponseJSON(
			c,
			http.StatusBadRequest,
			"INVALID_RATING_FROM",
			"rating_from must be a number",
			requestID,
		)
		return
	}

	ratingTo, err := parseOptionalFloat(
		c.Query("rating_to"),
	)

	if err != nil {
		response.ErrorResponseJSON(
			c,
			http.StatusBadRequest,
			"INVALID_RATING_TO",
			"rating_to must be a number",
			requestID,
		)
		return
	}

	if ratingFrom < 0 || ratingFrom > 10 {
		response.ErrorResponseJSON(
			c,
			http.StatusBadRequest,
			"INVALID_RATING_FROM",
			"rating_from must be between 0 and 10",
			requestID,
		)
		return
	}

	if ratingTo < 0 || ratingTo > 10 {
		response.ErrorResponseJSON(
			c,
			http.StatusBadRequest,
			"INVALID_RATING_TO",
			"rating_to must be between 0 and 10",
			requestID,
		)
		return
	}

	if ratingFrom > 0 &&
		ratingTo > 0 &&
		ratingFrom > ratingTo {

		response.ErrorResponseJSON(
			c,
			http.StatusBadRequest,
			"INVALID_RATING_RANGE",
			"rating_from cannot be greater than rating_to",
			requestID,
		)
		return
	}

	// -------------------------------------------------------------------------
	// Type
	// -------------------------------------------------------------------------

	movieType := strings.TrimSpace(
		c.Query("type"),
	)

	if movieType != "" &&
		!isValidMovieType(movieType) {

		response.ErrorResponseJSON(
			c,
			http.StatusBadRequest,
			"INVALID_MOVIE_TYPE",
			"invalid movie type",
			requestID,
		)
		return
	}

	// -------------------------------------------------------------------------
	// Genres
	// -------------------------------------------------------------------------

	genres := parseStringList(
		c.QueryArray("genre"),
	)

	if len(genres) > 20 {
		response.ErrorResponseJSON(
			c,
			http.StatusBadRequest,
			"TOO_MANY_GENRES",
			"too many genres",
			requestID,
		)
		return
	}

	// -------------------------------------------------------------------------
	// Countries
	// -------------------------------------------------------------------------

	countries := parseStringList(
		c.QueryArray("country"),
	)

	if len(countries) > 20 {
		response.ErrorResponseJSON(
			c,
			http.StatusBadRequest,
			"TOO_MANY_COUNTRIES",
			"too many countries",
			requestID,
		)
		return
	}

	// -------------------------------------------------------------------------
	// Sort
	// -------------------------------------------------------------------------

	sort := strings.TrimSpace(
		c.Query("sort"),
	)

	sortField, sortType, err := parseMovieSort(sort)

	if err != nil {
		response.ErrorResponseJSON(
			c,
			http.StatusBadRequest,
			"INVALID_SORT",
			err.Error(),
			requestID,
		)
		return
	}

	// -------------------------------------------------------------------------
	// Создаём внутренний запрос.
	// -------------------------------------------------------------------------

	request := model.MovieSearchRequest{
		Query: query,

		Page:  page,
		Limit: limit,

		YearFrom: yearFrom,
		YearTo:   yearTo,

		RatingFrom: ratingFrom,
		RatingTo:   ratingTo,

		Genres:    genres,
		Countries: countries,

		Type: movieType,

		SortField: sortField,
		SortType:  sortType,
	}

	// -------------------------------------------------------------------------
	// Service.
	// -------------------------------------------------------------------------

	result, err := h.service.SearchMovies(
		c.Request.Context(),
		request,
	)

	if err != nil {
		handleMovieSearchError(
			c,
			err,
			requestID,
		)
		return
	}

	response.JSON(
		c,
		http.StatusOK,
		result,
		requestID,
	)
}

// parsePositiveInt преобразует query parameter
// в положительное целое число.
//
// Если параметр отсутствует, возвращается defaultValue.
func parsePositiveInt(
	value string,
	defaultValue int,
) (int, error) {

	if value == "" {
		return defaultValue, nil
	}

	result, err := strconv.Atoi(value)

	if err != nil {
		return 0, err
	}

	if result < 1 {
		return 0, strconv.ErrSyntax
	}

	return result, nil
}

// parseOptionalInt преобразует необязательный
// integer parameter.
//
// Если параметр отсутствует, возвращается 0.
func parseOptionalInt(
	value string,
) (int, error) {

	if value == "" {
		return 0, nil
	}

	return strconv.Atoi(value)
}

// parseOptionalFloat преобразует необязательный
// float parameter.
//
// Если параметр отсутствует, возвращается 0.
func parseOptionalFloat(
	value string,
) (float64, error) {

	if value == "" {
		return 0, nil
	}

	return strconv.ParseFloat(value, 64)
}

// parseStringList очищает список строк.
//
// Например:
//
//	[" драма ", "", "триллер"]
//
// превращается в:
//
//	["драма", "триллер"]
func parseStringList(
	values []string,
) []string {

	result := make(
		[]string,
		0,
		len(values),
	)

	for _, value := range values {
		value = strings.TrimSpace(value)

		if value == "" {
			continue
		}

		result = append(
			result,
			value,
		)
	}

	return result
}

// isValidMovieType проверяет тип контента.
//
// Это значения, которые разрешены нашим API.
func isValidMovieType(
	movieType string,
) bool {

	switch movieType {
	case "movie":
		return true

	case "tv-series":
		return true

	case "cartoon":
		return true

	case "animated-series":
		return true

	case "anime":
		return true

	default:
		return false
	}
}

// parseMovieSort преобразует публичное значение
// sort нашего API в параметры KinopoiskDev.
//
// Наш API:
//
//	sort=rating_desc
//
// KinopoiskDev:
//
//	sortField=rating.kp
//	sortType=-1
func parseMovieSort(
	sort string,
) (string, int, error) {

	switch sort {

	case "":
		return "", 0, nil

	case "rating_desc":
		return "rating.kp", -1, nil

	case "rating_asc":
		return "rating.kp", 1, nil

	case "year_desc":
		return "year", -1, nil

	case "year_asc":
		return "year", 1, nil

	case "votes_desc":
		return "votes.kp", -1, nil

	default:
		return "", 0, fmt.Errorf(
			"invalid sort value: %s",
			sort,
		)
	}
}

// handleMovieSearchError преобразует ошибки Service/Provider
// в безопасные ошибки нашего API.
//
// Важно:
// клиенту никогда не отдаём внутренний текст ошибки
// или подробности реализации KinopoiskDev.
func handleMovieSearchError(
	c *gin.Context,
	err error,
	requestID string,
) {

	var providerErr *kinopoisk.Error

	if errors.As(err, &providerErr) {
		switch providerErr.StatusCode {

		case http.StatusUnauthorized,
			http.StatusForbidden:

			response.ErrorResponseJSON(
				c,
				http.StatusBadGateway,
				"MOVIE_PROVIDER_AUTH_ERROR",
				"Movie provider authentication failed",
				requestID,
			)

		case http.StatusTooManyRequests:

			response.ErrorResponseJSON(
				c,
				http.StatusServiceUnavailable,
				"MOVIE_PROVIDER_RATE_LIMIT",
				"Movie provider rate limit exceeded",
				requestID,
			)

		case http.StatusBadRequest:

			response.ErrorResponseJSON(
				c,
				http.StatusBadGateway,
				"MOVIE_PROVIDER_BAD_REQUEST",
				"Movie provider rejected the request",
				requestID,
			)

		case http.StatusNotFound:

			response.ErrorResponseJSON(
				c,
				http.StatusNotFound,
				"MOVIE_NOT_FOUND",
				"Movie not found",
				requestID,
			)

		default:

			response.ErrorResponseJSON(
				c,
				http.StatusBadGateway,
				"MOVIE_PROVIDER_ERROR",
				"Movie provider returned an error",
				requestID,
			)
		}

		return
	}

	response.ErrorResponseJSON(
		c,
		http.StatusInternalServerError,
		"INTERNAL_ERROR",
		"Internal server error",
		requestID,
	)
}
