package cache

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"

	"cinema-api/internal/model"
)

// RedisMovieCache реализует MovieCache через Redis.
type RedisMovieCache struct {
	redis *RedisClient
	ttl   time.Duration
}

// NewRedisMovieCache создаёт Redis-кэш фильмов.
func NewRedisMovieCache(
	redisClient *RedisClient,
	ttl time.Duration,
) *RedisMovieCache {

	return &RedisMovieCache{
		redis: redisClient,
		ttl:   ttl,
	}
}

// Get получает фильм из Redis.
func (c *RedisMovieCache) Get(
	ctx context.Context,
	id int64,
) (*model.Movie, bool, error) {

	key := movieKey(id)

	value, err := c.redis.client.Get(
		ctx,
		key,
	).Result()

	if errors.Is(err, redis.Nil) {
		// redis.Nil означает обычный cache miss,
		// а не ошибку Redis.
		return nil, false, nil
	}

	if err != nil {
		return nil, false, fmt.Errorf(
			"get movie from redis: %w",
			err,
		)
	}

	var movie model.Movie

	if err := json.Unmarshal(
		[]byte(value),
		&movie,
	); err != nil {
		return nil, false, fmt.Errorf(
			"decode cached movie: %w",
			err,
		)
	}

	return &movie, true, nil
}

// Set сохраняет фильм в Redis.
func (c *RedisMovieCache) Set(
	ctx context.Context,
	movie *model.Movie,
) error {

	if movie == nil {
		return nil
	}

	data, err := json.Marshal(movie)

	if err != nil {
		return fmt.Errorf(
			"encode movie for redis: %w",
			err,
		)
	}

	key := movieKey(movie.ID)

	if err := c.redis.client.Set(
		ctx,
		key,
		data,
		c.ttl,
	).Err(); err != nil {

		return fmt.Errorf(
			"set movie in redis: %w",
			err,
		)
	}

	return nil
}

// Delete удаляет фильм из Redis.
func (c *RedisMovieCache) Delete(
	ctx context.Context,
	id int64,
) error {

	return c.redis.client.Del(
		ctx,
		movieKey(id),
	).Err()
}

// movieKey формирует ключ Redis.
//
// Например:
//
//	movie:550
//
// Используем namespace "movie:",
// чтобы в будущем можно было хранить:
//
//	movie:550
//	search:interstellar:1
//	genres:all
//	popular:1
func movieKey(id int64) string {
	return "movie:" + strconv.FormatInt(id, 10)
}
