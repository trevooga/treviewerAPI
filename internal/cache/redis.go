package cache

import (
	"cinema-api/internal/config"
	"context"

	"github.com/redis/go-redis/v9"
)

// RedisConfig содержит настройки подключения к Redis.

// RedisClient является нашей обёрткой над go-redis.
//
// Мы не передаём *redis.Client по всему приложению.
// Это позволяет централизовать работу с Redis.
type RedisClient struct {
	client *redis.Client
}

// NewRedisClient создаёт Redis-клиент.
func NewRedisClient(
	cfg config.RedisConfig,
) *RedisClient {

	client := redis.NewClient(&redis.Options{
		Addr:         cfg.Addr,
		Password:     cfg.Password,
		DB:           cfg.DB,
		PoolSize:     cfg.PoolSize,
		MinIdleConns: cfg.MinIdleConns,
		DialTimeout:  cfg.DialTimeout,
		ReadTimeout:  cfg.ReadTimeout,
		WriteTimeout: cfg.WriteTimeout,
	})

	return &RedisClient{
		client: client,
	}
}

// Ping проверяет соединение с Redis.
//
// Мы будем вызывать его при старте приложения,
// чтобы сразу понимать, доступен ли Redis.
func (r *RedisClient) Ping(
	ctx context.Context,
) error {
	return r.client.Ping(ctx).Err()
}

// Close закрывает Redis connection pool.
func (r *RedisClient) Close() error {
	return r.client.Close()
}
