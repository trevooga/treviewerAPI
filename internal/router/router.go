package router

import (
	"log/slog"

	"github.com/gin-gonic/gin"

	"cinema-api/internal/auth"
	"cinema-api/internal/handler"
	"cinema-api/internal/middleware"
)

func Setup(
	logger *slog.Logger,
	healthHandler *handler.HealthHandler,
	movieHandler *handler.MovieHandler,
	videoHandler *handler.VideoHandler,
	userHandlers UserHandlers,
	tokens *auth.TokenManager,
	rateLimiter *middleware.RateLimiter,
	authRateLimiter *middleware.RateLimiter,
	corsAllowedOrigins string,
) *gin.Engine {

	r := gin.New()

	// ---------------------------------------------------------
	// MIDDLEWARE
	// ---------------------------------------------------------

	r.Use(gin.Recovery())
	r.Use(middleware.RequestID())
	r.Use(middleware.SecurityHeaders())
	r.Use(middleware.Logger(logger))
	r.Use(middleware.CORS(corsAllowedOrigins))
	r.Use(rateLimiter.Middleware())

	// ---------------------------------------------------------
	// HEALTH
	// ---------------------------------------------------------

	r.GET(
		"/health",
		healthHandler.Health,
	)

	// ---------------------------------------------------------
	// API V1
	// ---------------------------------------------------------

	api := r.Group("/api/v1")

	// ---------------------------------------------------------
	// MOVIES
	// ---------------------------------------------------------

	movies := api.Group("/movies")
	{
		// Поиск фильмов.
		//
		// GET /api/v1/movies/search
		movies.GET(
			"/search",
			movieHandler.SearchMovies,
		)

		// Подборки фильмов по жанрам.
		//
		// GET /api/v1/movies/collections
		// GET /api/v1/movies/collections?genre=драма
		// GET /api/v1/movies/collections/драма
		//
		// Основной контракт фронтенда — query-параметр genre.
		// Маршрут должен быть зарегистрирован до динамических
		// маршрутов /:id, иначе запрос попадёт в GetMovie.
		movies.GET(
			"/collections",
			movieHandler.MovieCollections,
		)

		movies.GET(
			"/collections/:genre",
			movieHandler.MovieCollections,
		)

		// Получение URL видеоплеера.
		//
		// GET /api/v1/movies/:id/player
		movies.GET(
			"/:id/player",
			videoHandler.GetPlayer,
		)

		// Получение информации о фильме.
		//
		// GET /api/v1/movies/:id
		movies.GET(
			"/:id",
			movieHandler.GetMovie,
		)
	}

	RegisterUserRoutes(api, userHandlers, tokens, authRateLimiter)

	return r
}
