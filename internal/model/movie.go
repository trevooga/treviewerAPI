package model

import "fmt"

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

	// Palette — необязательная палитра, вычисленная из постера.
	// Она опускается (nil), когда палитра недоступна, поэтому старые
	// клиенты продолжают получать прежний JSON без изменений.
	Palette *MoviePalette `json:"palette,omitempty"`
}

// MoviePalette — компактный набор цветов для оформления страницы фильма.
//
// Все значения нормализованы сервером к виду #RRGGBB.
type MoviePalette struct {
	Background string `json:"background"`
	Surface    string `json:"surface"`
	Accent     string `json:"accent"`
	Text       string `json:"text"`
}

// Validate проверяет, что палитра заполнена целиком и каждый цвет имеет
// строгий формат #RRGGBB. Возвращает ошибку для неполных или
// некорректных значений, чтобы клиент никогда не применял произвольный CSS.
func (p MoviePalette) Validate() error {
	colors := []struct {
		name  string
		value string
	}{
		{"background", p.Background},
		{"surface", p.Surface},
		{"accent", p.Accent},
		{"text", p.Text},
	}

	for _, color := range colors {
		if !isHexColor(color.value) {
			return fmt.Errorf(
				"palette %s must be #RRGGBB, got %q",
				color.name,
				color.value,
			)
		}
	}

	return nil
}

// isHexColor принимает только полный шестизначный hex-цвет с ведущим '#'.
func isHexColor(value string) bool {
	if len(value) != 7 || value[0] != '#' {
		return false
	}

	for i := 1; i < len(value); i++ {
		c := value[i]

		switch {
		case c >= '0' && c <= '9':
		case c >= 'a' && c <= 'f':
		case c >= 'A' && c <= 'F':
		default:
			return false
		}
	}

	return true
}

// NeutralMoviePalette возвращает фиксированную читаемую палитру для
// случаев, когда постер отсутствует или непригоден. Значение возвращается
// по копии, поэтому вызывающий код не может изменить общий глобальный цвет.
func NeutralMoviePalette() MoviePalette {
	return MoviePalette{
		Background: "#0e1116",
		Surface:    "#1a2028",
		Accent:     "#e6b422",
		Text:       "#f4f6fa",
	}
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
