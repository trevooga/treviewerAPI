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
	userHandler *handler.UserHandler,
	socialHandler *handler.SocialHandler,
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

	RegisterUserRoutes(api, userHandler, socialHandler, tokens, authRateLimiter)

	return r
}
