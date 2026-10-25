package handler

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"cinema-api/internal/middleware"
	"cinema-api/internal/response"
	"cinema-api/internal/service"
)

const maxBodyBytes = 1 << 20 // 1 MiB

// bindJSON читает тело запроса в dst (не больше 1 MiB, без неизвестных полей).
// При ошибке сам отвечает клиенту и возвращает false.
func bindJSON(c *gin.Context, dst any) bool {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxBodyBytes)

	dec := json.NewDecoder(c.Request.Body)
	dec.DisallowUnknownFields()

	if err := dec.Decode(dst); err != nil {
		requestID := middleware.GetRequestID(c)

		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			response.ErrorResponseJSON(
				c,
				http.StatusRequestEntityTooLarge,
				"REQUEST_TOO_LARGE",
				"Request body too large",
				requestID,
			)
			return false
		}

		response.ErrorResponseJSON(
			c,
			http.StatusBadRequest,
			"INVALID_JSON",
			"Invalid JSON body",
			requestID,
		)
		return false
	}
	return true
}

// handleServiceError переводит ошибки сервисов в ответы API.
// Внутренние ошибки пишутся в лог, клиенту уходит общий ответ без деталей.
func handleServiceError(c *gin.Context, logger *slog.Logger, err error) {
	requestID := middleware.GetRequestID(c)

	var limited *service.RateLimitError

	switch {
	case errors.As(err, &limited):
		seconds := int(limited.RetryAfter.Seconds()) + 1
		c.Header("Retry-After", strconv.Itoa(seconds))
		response.ErrorResponseJSON(c, http.StatusTooManyRequests, "SPAM_LIMIT",
			"Too many actions, try again in "+strconv.Itoa(seconds)+" s", requestID)

	case errors.Is(err, service.ErrMessagesForbidden):
		response.ErrorResponseJSON(c, http.StatusForbidden, "MESSAGES_FORBIDDEN", "User does not accept messages from you", requestID)

	case errors.Is(err, service.ErrNoKeys):
		response.ErrorResponseJSON(c, http.StatusConflict, "RECIPIENT_NO_KEYS", "Recipient has not set up encrypted messages yet", requestID)

	case errors.Is(err, service.ErrInvalidInput):
		message := strings.TrimPrefix(err.Error(), service.ErrInvalidInput.Error()+": ")
		response.ErrorResponseJSON(c, http.StatusBadRequest, "INVALID_INPUT", message, requestID)

	case errors.Is(err, service.ErrInvalidCredentials):
		response.ErrorResponseJSON(c, http.StatusUnauthorized, "INVALID_CREDENTIALS", "Invalid username or password", requestID)

	case errors.Is(err, service.ErrNotFound):
		response.ErrorResponseJSON(c, http.StatusNotFound, "NOT_FOUND", "Not found", requestID)

	case errors.Is(err, service.ErrAlreadyExists):
		response.ErrorResponseJSON(c, http.StatusConflict, "ALREADY_EXISTS", "Already exists", requestID)

	default:
		logger.Error(
			"internal error",
			"method", c.Request.Method,
			"path", c.FullPath(),
			"request_id", requestID,
			"error", err,
		)
		response.ErrorResponseJSON(c, http.StatusInternalServerError, "INTERNAL_ERROR", "Internal server error", requestID)
	}
}

// currentUID достаёт id пользователя, положенного middleware.RequireAuth.
func currentUID(c *gin.Context) (int64, bool) {
	uid, ok := middleware.GetUserID(c)
	if !ok {
		response.ErrorResponseJSON(
			c,
			http.StatusUnauthorized,
			"UNAUTHORIZED",
			"Authentication required",
			middleware.GetRequestID(c),
		)
		return 0, false
	}
	return uid, true
}

// pathID читает положительное целое из параметра пути (например, :id). При ошибке отвечает 400.
func pathID(c *gin.Context, name string) (int64, bool) {
	id, err := strconv.ParseInt(c.Param(name), 10, 64)
	if err != nil || id <= 0 {
		response.ErrorResponseJSON(
			c,
			http.StatusBadRequest,
			"INVALID_ID",
			name+" must be a positive integer",
			middleware.GetRequestID(c),
		)
		return 0, false
	}
	return id, true
}

// paginationParams читает ?page=&limit= так же, как SearchMovies:
// page с 1, limit до maxSearchLimit. Возвращает limit и offset для сервиса.
// Использует parsePositiveInt и константы из файла с поиском фильмов.
func paginationParams(c *gin.Context) (limit, offset int, ok bool) {
	requestID := middleware.GetRequestID(c)

	page, err := parsePositiveInt(c.Query("page"), defaultSearchPage)
	if err != nil {
		response.ErrorResponseJSON(
			c,
			http.StatusBadRequest,
			"INVALID_PAGE",
			"page must be a positive integer",
			requestID,
		)
		return 0, 0, false
	}

	limit, err = parsePositiveInt(c.Query("limit"), defaultSearchLimit)
	if err != nil || limit > maxSearchLimit {
		response.ErrorResponseJSON(
			c,
			http.StatusBadRequest,
			"INVALID_LIMIT",
			"limit must be between 1 and 50",
			requestID,
		)
		return 0, 0, false
	}

	return limit, (page - 1) * limit, true
}
