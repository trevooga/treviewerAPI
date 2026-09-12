package handler

import (
	"log/slog"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"cinema-api/internal/middleware"
	"cinema-api/internal/response"
	"cinema-api/internal/service"
	"errors"

	"cinema-api/internal/client/kinopoisk"
)

type MovieHandler struct {
	service *service.MovieService
}

func NewMovieHandler(
	movieService *service.MovieService,
) *MovieHandler {
	return &MovieHandler{
		service: movieService,
	}
}

// GetMovie возвращает информацию о фильме по ID Кинопоиска.
//
// GET /api/v1/movies/:id
func (h *MovieHandler) GetMovie(c *gin.Context) {
	requestID := middleware.GetRequestID(c)

	id, err := strconv.ParseInt(
		c.Param("id"),
		10,
		64,
	)

	if err != nil {
		var providerErr *kinopoisk.Error

		if errors.As(err, &providerErr) {
			switch providerErr.StatusCode {
			case http.StatusNotFound:
				response.ErrorResponseJSON(
					c,
					http.StatusNotFound,
					"MOVIE_NOT_FOUND",
					"Movie not found",
					requestID,
				)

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

		return
	}

	movie, err := h.service.GetMovie(
		c.Request.Context(),
		id,
	)

	if err != nil {
		logger := slog.Default()

		logger.Error(
			"failed to retrieve movie",
			"movie_id", id,
			"error", err,
			"request_id", requestID,
		)
		response.ErrorResponseJSON(
			c,
			http.StatusBadGateway,
			"MOVIE_PROVIDER_ERROR",
			"Failed to retrieve movie information",
			requestID,
		)

		return
	}

	response.JSON(
		c,
		http.StatusOK,
		movie,
		requestID,
	)
}
