package model

// MovieSearchRequest содержит параметры поиска фильмов.
//
// Это внутренняя модель нашего API.
// Она не зависит от KinopoiskDev.
type MovieSearchRequest struct {
	// Полнотекстовый поиск по названию.
	Query string

	// Пагинация.
	Page  int
	Limit int

	// Диапазон года выпуска.
	YearFrom int
	YearTo   int

	// Диапазон рейтинга Кинопоиска.
	RatingFrom float64
	RatingTo   float64

	// Жанры.
	//
	// Например:
	// []string{"драма", "триллер"}
	Genres []string

	// Страны.
	//
	// Например:
	// []string{"США", "Великобритания"}
	Countries []string

	// Тип контента.
	//
	// Допустимые значения KinopoiskDev:
	// movie
	// tv-series
	// cartoon
	// animated-series
	// anime
	Type string

	// Сортировка.
	//
	// Например:
	// SortField = "rating.kp"
	// SortType  = -1
	//
	// -1 — по убыванию
	//  1 — по возрастанию
	SortField string
	SortType  int
}
