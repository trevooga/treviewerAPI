package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/joho/godotenv"

	"cinema-api/internal/auth"
	"cinema-api/internal/cache"
	"cinema-api/internal/client"
	"cinema-api/internal/client/kinopoisk"
	"cinema-api/internal/config"
	"cinema-api/internal/handler"
	"cinema-api/internal/middleware"
	"cinema-api/internal/realtime"
	"cinema-api/internal/repository"
	"cinema-api/internal/router"
	"cinema-api/internal/service"
)

func main() {
	_ = godotenv.Load()

	cfg := config.Load()

	logger := slog.New(
		slog.NewTextHandler(
			os.Stdout,
			&slog.HandlerOptions{
				Level: slog.LevelInfo,
			},
		),
	)

	logger.Info("starting cinema API")
	if !cfg.Security.CookieSecure {
		logger.Warn("session cookies can be sent over HTTP", "cookie_secure", cfg.Security.CookieSecure)
	}

	httpClient := &http.Client{
		Timeout: 10 * time.Second,
	}

	// Redis

	redisClient := cache.NewRedisClient(cfg.Redis)

	redisPingContext, redisPingCancel := context.WithTimeout(
		context.Background(),
		5*time.Second,
	)

	if err := redisClient.Ping(redisPingContext); err != nil {
		redisPingCancel()

		logger.Error(
			"failed to connect to Redis",
			"error", err,
			"address", cfg.Redis.Addr,
		)

		_ = redisClient.Close()
		os.Exit(1)
	}

	redisPingCancel()

	logger.Info(
		"Redis connection established",
		"address", cfg.Redis.Addr,
	)

	movieCache := cache.NewRedisMovieCache(
		redisClient,
		cfg.Redis.MovieCacheTTL,
	)

	//Postgres
	ctx, cancel := context.WithTimeout(
		context.Background(),
		10*time.Second,
	)
	defer cancel()

	postgresClient, err := client.NewPGPool(ctx, cfg.Database)
	if err != nil {
		logger.Error(
			"failed to establish connection to database",
			"host", cfg.Database.URL,
			"error", err,
		)
		os.Exit(1)
	}

	defer postgresClient.Close()

	if err := postgresClient.Ping(ctx); err != nil {
		logger.Error(
			"unsuccessful ping to database",
			"host", cfg.Database.URL,
			"error", err,
		)
		os.Exit(1)
	}

	logger.Info(
		"database connection established",
		"host", cfg.Database.URL,
	)

	if err := service.Migrate(ctx, postgresClient); err != nil {
		logger.Error("failed to migrate database", "error", err)
		os.Exit(1)
	}

	logger.Info("database migrated")

	repo := repository.New(postgresClient)
	shutdownContext, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	messageEvents := realtime.NewMessageEvents()
	go messageEvents.Run(shutdownContext, postgresClient.Config().ConnConfig, logger)

	userService, err := service.NewUserService(repo, cfg.Security.UsernameHashKey)
	if err != nil {
		logger.Error("failed to create user service", "error", err)
		os.Exit(1)
	}
	antispam := service.NewAntispam(cache.NewQuota(redisClient), logger)
	socialService := service.NewSocialService(repo, antispam)
	profileService := service.NewProfileService(repo, userService, antispam)
	messageService := service.NewMessageService(repo, profileService, antispam)

	tokens, err := auth.NewTokenManager(cfg.Security.JWTSecret, cfg.Security.JWTTTL)
	if err != nil {
		logger.Error("failed to create token manager", "error", err)
		os.Exit(1)
	}

	userHandlers := router.UserHandlers{
		User:     handler.NewUserHandler(userService, tokens, logger, cfg.Security.CookieSecure),
		Social:   handler.NewSocialHandler(socialService, logger),
		Profile:  handler.NewProfileHandler(profileService, logger),
		Messages: handler.NewMessageHandler(messageService, profileService, logger),
		Events:   handler.NewEventHandler(messageEvents, repo, logger),
	}

	// KinopoiskDev

	kinopoiskClient := kinopoisk.NewClient(
		httpClient,
		cfg.Kinopoisk.BaseURL,
		cfg.Kinopoisk.APIKey,
	)

	// Services

	movieService := service.NewMovieService(
		kinopoiskClient,
		movieCache,
		logger,
	)

	videoService := service.NewVideoService(
		cfg.Pleer.BaseURL,
	)

	// Handlers

	healthHandler := handler.NewHealthHandler()

	movieHandler := handler.NewMovieHandler(
		movieService,
	)

	videoHandler := handler.NewVideoHandler(
		movieService,
		videoService,
	)

	// Middleware

	rateLimiter := middleware.NewRateLimiter(
		cfg.Security.RateLimitRequests,
		cfg.Security.RateLimitWindow,
	)

	authRateLimiter := middleware.NewRateLimiter(
		10,
		time.Minute,
	)

	// Router

	r := router.Setup(
		logger,
		healthHandler,
		movieHandler,
		videoHandler,
		userHandlers,
		tokens,
		rateLimiter,
		authRateLimiter,
		cfg.Security.CORSAllowedOrigins,
	)

	// HTTP server

	server := &http.Server{
		Addr:    cfg.Server.Host + ":" + cfg.Server.Port,
		Handler: r,

		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	serverErrors := make(chan error, 1)

	go func() {
		logger.Info(
			"HTTP server started",
			"address", server.Addr,
		)

		serverErrors <- server.ListenAndServe()
	}()

	select {
	case err := <-serverErrors:
		if !errors.Is(err, http.ErrServerClosed) {
			logger.Error(
				"HTTP server failed",
				"error", err,
			)

			logger.Info("closing Postgres connection pool")
			postgresClient.Close()

			if closeErr := redisClient.Close(); closeErr != nil {
				logger.Error(
					"failed to close Redis connection",
					"error", closeErr,
				)
			}
			os.Exit(1)
		}

	case <-shutdownContext.Done():
		logger.Info("shutdown signal received")
	}

	gracefulShutdownContext, cancel := context.WithTimeout(
		context.Background(),
		10*time.Second,
	)

	defer cancel()

	logger.Info("shutting down HTTP server")

	if err := server.Shutdown(gracefulShutdownContext); err != nil {
		logger.Error(
			"graceful shutdown failed",
			"error", err,
		)

		if closeErr := server.Close(); closeErr != nil {
			logger.Error(
				"failed to close HTTP server",
				"error", closeErr,
			)
		}
	}

	logger.Info("closing Redis connection")

	if err := redisClient.Close(); err != nil {
		logger.Error(
			"failed to close Redis connection",
			"error", err,
		)
	}

	logger.Info("closing Postgres connection pool")
	postgresClient.Close()

	logger.Info("cinema API stopped")
}
