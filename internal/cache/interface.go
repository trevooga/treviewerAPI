package cache

import (
	"context"

	"cinema-api/internal/model"
)

// MovieCache описывает операции с кэшем фильмов.
//
// Service работает только с этим интерфейсом и не знает,
// используется Redis, in-memory cache или другая система.
//
// Это позволяет легко заменить реализацию кэша,
// не изменяя MovieService.
type MovieCache interface {
	// Get пытается получить фильм из кэша.

	// movie == nil, found == false означает cache miss.
	Get(
		ctx context.Context,
		id int64,
	) (*model.Movie, bool, error)

	// Set сохраняет фильм в кэш.
	Set(
		ctx context.Context,
		movie *model.Movie,
	) error

	// Delete удаляет фильм из кэша.
	Delete(
		ctx context.Context,
		id int64,
	) error
}
