package model

// Movie представляет фильм или сериал
// внутри нашего приложения.
//
// Это наша собственная domain-модель.
// Она не должна зависеть от структуры ответа KinopoiskDev.
type Movie struct {
	ID int64 `json:"id"`

	Name string `json:"name"`

	AlternativeName string `json:"alternative_name,omitempty"`

	Year int `json:"year,omitempty"`

	Description string `json:"description,omitempty"`

	ShortDescription string `json:"short_description,omitempty"`

	Type string `json:"type"`

	IsSeries bool `json:"is_series"`

	MovieLength int `json:"movie_length,omitempty"`

	SeriesLength int `json:"series_length,omitempty"`

	TotalSeriesLength int `json:"total_series_length,omitempty"`

	AgeRating int `json:"age_rating,omitempty"`

	Rating MovieRating `json:"rating"`

	Votes MovieVotes `json:"votes"`

	Poster *Poster `json:"poster,omitempty"`

	Backdrop *Backdrop `json:"backdrop,omitempty"`

	Genres []Genre `json:"genres,omitempty"`

	Countries []Country `json:"countries,omitempty"`

	Persons []Person `json:"persons,omitempty"`
}

type MovieRating struct {
	KP      float64 `json:"kp"`
	IMDB    float64 `json:"imdb"`
	TMDB    float64 `json:"tmdb"`
	Film    float64 `json:"film"`
	Russian float64 `json:"russian"`
}

type MovieVotes struct {
	KP   int64 `json:"kp"`
	IMDB int64 `json:"imdb"`
	TMDB int64 `json:"tmdb"`
}

type Poster struct {
	URL        string `json:"url"`
	PreviewURL string `json:"preview_url,omitempty"`
}

type Backdrop struct {
	URL        string `json:"url"`
	PreviewURL string `json:"preview_url,omitempty"`
}

type Genre struct {
	Name string `json:"name"`
}

type Country struct {
	Name string `json:"name"`
}

type Person struct {
	ID         int64    `json:"id"`
	Name       string   `json:"name"`
	EnName     string   `json:"en_name,omitempty"`
	Photo      string   `json:"photo,omitempty"`
	Profession []string `json:"profession,omitempty"`
}

// MovieSearchResult содержит страницу результатов поиска.
type MovieSearchResult struct {
	Docs       []Movie `json:"docs"`
	Total      int     `json:"total"`
	Page       int     `json:"page"`
	Limit      int     `json:"limit"`
	TotalPages int     `json:"total_pages"`
}
