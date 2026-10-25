package config

import (
	"fmt"
	"os"
	"strconv"
	"time"
)

type Config struct {
	Server    ServerConfig
	Database  DatabaseConfig
	Kinopoisk KinopoiskConfig
	Pleer     PleerConfig
	Security  SecurityConfig
	Redis     RedisConfig
}

type PleerConfig struct {
	BaseURL string
}

type ServerConfig struct {
	Host string
	Port string
}

type DatabaseConfig struct {
	URL         string
	Port        string
	User        string
	Password    string
	DB          string
	MinPoolSize string
	MaxPoolSize string
}

type KinopoiskConfig struct {
	APIKey  string
	BaseURL string
}

type SecurityConfig struct {
	CORSAllowedOrigins string

	RateLimitRequests int
	RateLimitWindow   time.Duration
	UsernameHashKey   string
	JWTSecret         string
	JWTTTL            time.Duration
	// CookieSecure ставит флаг Secure на куку сессии. Выключайте только для локальной разработки по HTTP.
	CookieSecure bool
}

func Load() Config {
	return Config{
		Server: ServerConfig{
			Host: getEnv("SERVER_HOST", "0.0.0.0"),
			Port: getEnv("SERVER_PORT", "8080"),
		},

		Database: DatabaseConfig{
			URL:         getEnv("DATABASE_URL", "127.0.0.1"),
			Port:        getEnv("DATABASE_PORT", "5432"),
			User:        getEnv("DATABASE_USER", "postgres"),
			Password:    getEnv("DATABASE_PASSWORD", "postgres"),
			DB:          getEnv("DATABASE_DB", "postgres"),
			MinPoolSize: getEnv("DATABASE_MIN_POOLSIZE", "10"),
			MaxPoolSize: getEnv("DATABASE_MAX_POOLSIZE", "30"),
		},

		Kinopoisk: KinopoiskConfig{
			APIKey: getEnv(
				"KINOPOISK_API_KEY",
				"",
			),

			BaseURL: getEnv(
				"KINOPOISK_BASE_URL",
				"https://api.poiskkino.dev",
			),
		},

		Security: SecurityConfig{
			CORSAllowedOrigins: getEnv(
				"CORS_ALLOWED_ORIGINS",
				"http://localhost:3000",
			),

			RateLimitRequests: getEnvInt(
				"RATE_LIMIT_REQUESTS",
				100,
			),

			RateLimitWindow: getEnvDuration(
				"RATE_LIMIT_WINDOW",
				time.Minute,
			),

			UsernameHashKey: getEnv(
				"USERNAME_HASH_KEY",
				"",
			),

			JWTSecret: getEnv(
				"JWT_SECRET",
				"",
			),

			JWTTTL: getEnvDuration(
				"JWT_TTL",
				30*24*time.Hour,
			),

			CookieSecure: getEnvBool(
				"COOKIE_SECURE",
				true,
			),
		},

		Pleer: PleerConfig{
			BaseURL: getEnv(
				"PLEER_BASE_URL",
				"https://kinodivbox.github.io/iframe",
			),
		},

		Redis: RedisConfig{
			Addr: getEnv(
				"REDIS_ADDR",
				"127.0.0.1:6379",
			),

			Password: getEnv(
				"REDIS_PASSWORD",
				"",
			),

			DB: getEnvInt(
				"REDIS_DB",
				0,
			),

			PoolSize: getEnvInt(
				"REDIS_POOL_SIZE",
				20,
			),

			MinIdleConns: getEnvInt(
				"REDIS_MIN_IDLE_CONNS",
				5,
			),

			DialTimeout: getEnvDuration(
				"REDIS_DIAL_TIMEOUT",
				5*time.Second,
			),

			ReadTimeout: getEnvDuration(
				"REDIS_READ_TIMEOUT",
				2*time.Second,
			),

			WriteTimeout: getEnvDuration(
				"REDIS_WRITE_TIMEOUT",
				2*time.Second,
			),

			MovieCacheTTL: getEnvDuration(
				"MOVIE_CACHE_TTL",
				30*time.Minute,
			),
		},
	}
}

func getEnv(key string, fallback string) string {
	value := os.Getenv(key)

	if value == "" {
		return fallback
	}

	return value
}

func getEnvBool(key string, fallback bool) bool {
	value, err := strconv.ParseBool(os.Getenv(key))
	if err != nil {
		return fallback
	}
	return value
}

func getEnvInt(key string, fallback int) int {
	value := os.Getenv(key)

	if value == "" {
		return fallback
	}

	result, err := strconv.Atoi(value)

	if err != nil {
		return fallback
	}

	return result
}

func getEnvDuration(
	key string,
	fallback time.Duration,
) time.Duration {

	value := os.Getenv(key)

	if value == "" {
		return fallback
	}

	result, err := time.ParseDuration(value)

	if err != nil {
		return fallback
	}

	return result
}

type RedisConfig struct {
	Addr         string
	Password     string
	DB           int
	PoolSize     int
	MinIdleConns int

	DialTimeout  time.Duration
	ReadTimeout  time.Duration
	WriteTimeout time.Duration

	MovieCacheTTL time.Duration
}

func (cfg DatabaseConfig) ToDSN() string {
	return fmt.Sprintf("postgres://%s:%s@%s/%s?pool_min_conns=%s&pool_max_conns=%s&sslmode=disable",
		cfg.User,
		cfg.Password,
		cfg.URL,
		cfg.DB,
		cfg.MinPoolSize,
		cfg.MaxPoolSize,
	)
}
