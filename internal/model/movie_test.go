package model

import (
	"encoding/json"
	"strconv"
	"testing"
)

// Этот файл фиксирует контракт необязательной палитры постеров на границе
// JSON-представления Movie. Реализация должна предоставить:
//
//	type MoviePalette struct {
//	    Background string `json:"background"`
//	    Surface    string `json:"surface"`
//	    Accent     string `json:"accent"`
//	    Text       string `json:"text"`
//	}
//
// поле Movie.Palette *MoviePalette `json:"palette,omitempty"`,
// метод MoviePalette.Validate() error и функцию NeutralMoviePalette().
//
// Четыре ключа стабильны; дополнительные ключи (например, для backdrop)
// допускаются, но не обязательны.

// assertPaletteHex проверяет строгий формат #RRGGBB, который ожидает
// фронтенд перед применением CSS-переменных.
func assertPaletteHex(t *testing.T, field, value string) {
	t.Helper()

	if len(value) != 7 || value[0] != '#' {
		t.Fatalf("%s = %q, want #RRGGBB", field, value)
	}

	if _, err := strconv.ParseUint(value[1:], 16, 32); err != nil {
		t.Fatalf("%s = %q, want hex digits", field, value)
	}
}

// assertPaletteEqual сравнивает только четыре стабильных цвета, чтобы
// дополнительные поля палитры не влияли на контракт.
func assertPaletteEqual(t *testing.T, want, got MoviePalette) {
	t.Helper()

	if want.Background != got.Background ||
		want.Surface != got.Surface ||
		want.Accent != got.Accent ||
		want.Text != got.Text {
		t.Fatalf("palette mismatch:\nwant: %+v\ngot:  %+v", want, got)
	}
}

func TestMovieJSONWithoutPaletteDecodes(t *testing.T) {
	t.Parallel()

	const legacyJSON = `{
		"id": 550,
		"name": "Бойцовский клуб",
		"type": "movie",
		"is_series": false,
		"rating": {"kp": 8.8},
		"votes": {"kp": 100},
		"poster": {"url": "https://example.com/poster.jpg"},
		"genres": [{"name": "драма"}]
	}`

	var movie Movie

	if err := json.Unmarshal([]byte(legacyJSON), &movie); err != nil {
		t.Fatalf("decode legacy movie: %v", err)
	}

	if movie.Palette != nil {
		t.Fatalf("expected nil palette for legacy payload, got %+v", movie.Palette)
	}

	if movie.ID != 550 {
		t.Fatalf("expected ID 550, got %d", movie.ID)
	}

	if movie.Name != "Бойцовский клуб" {
		t.Fatalf("expected name to be preserved, got %q", movie.Name)
	}

	if movie.Type != "movie" {
		t.Fatalf("expected type movie, got %q", movie.Type)
	}

	if movie.IsSeries {
		t.Fatal("expected is_series false")
	}

	if movie.Rating.KP != 8.8 {
		t.Fatalf("expected rating 8.8, got %v", movie.Rating.KP)
	}

	if movie.Poster == nil || movie.Poster.URL != "https://example.com/poster.jpg" {
		t.Fatalf("expected poster to be preserved, got %+v", movie.Poster)
	}

	if len(movie.Genres) != 1 || movie.Genres[0].Name != "драма" {
		t.Fatalf("expected genres to be preserved, got %+v", movie.Genres)
	}

	encoded, err := json.Marshal(movie)
	if err != nil {
		t.Fatalf("encode movie without palette: %v", err)
	}

	var raw map[string]json.RawMessage
	if err := json.Unmarshal(encoded, &raw); err != nil {
		t.Fatalf("decode encoded movie: %v", err)
	}

	if _, ok := raw["palette"]; ok {
		t.Fatal("palette must be omitted for a movie without a palette")
	}

	for _, key := range []string{"id", "name", "type", "is_series", "poster"} {
		if _, ok := raw[key]; !ok {
			t.Fatalf("expected %q to remain in movie JSON", key)
		}
	}
}

func TestMovieJSONPaletteRoundTrip(t *testing.T) {
	t.Parallel()

	movie := Movie{
		ID:   550,
		Name: "Бойцовский клуб",
		Palette: &MoviePalette{
			Background: "#0e1116",
			Surface:    "#1a2028",
			Accent:     "#e6b422",
			Text:       "#f4f6fa",
		},
	}

	if err := movie.Palette.Validate(); err != nil {
		t.Fatalf("palette should be valid: %v", err)
	}

	encoded, err := json.Marshal(movie)
	if err != nil {
		t.Fatalf("encode movie with palette: %v", err)
	}

	var raw map[string]json.RawMessage
	if err := json.Unmarshal(encoded, &raw); err != nil {
		t.Fatalf("decode encoded movie: %v", err)
	}

	paletteRaw, ok := raw["palette"]
	if !ok {
		t.Fatal("expected palette key in movie JSON")
	}

	var paletteFields map[string]json.RawMessage
	if err := json.Unmarshal(paletteRaw, &paletteFields); err != nil {
		t.Fatalf("decode palette object: %v", err)
	}

	wantFields := map[string]string{
		"background": movie.Palette.Background,
		"surface":    movie.Palette.Surface,
		"accent":     movie.Palette.Accent,
		"text":       movie.Palette.Text,
	}

	for field, want := range wantFields {
		fieldRaw, ok := paletteFields[field]
		if !ok {
			t.Fatalf("expected stable palette key %q", field)
		}

		var got string
		if err := json.Unmarshal(fieldRaw, &got); err != nil {
			t.Fatalf("decode palette field %q: %v", field, err)
		}

		if got != want {
			t.Fatalf("palette field %q = %q, want %q", field, got, want)
		}

		assertPaletteHex(t, field, got)
	}

	// RedisMovieCache хранит model.Movie как JSON, поэтому декодирование
	// должно сохранять палитру без повторной генерации.
	var decoded Movie
	if err := json.Unmarshal(encoded, &decoded); err != nil {
		t.Fatalf("decode cached movie: %v", err)
	}

	if decoded.Palette == nil {
		t.Fatal("expected palette to survive Redis JSON round-trip")
	}

	assertPaletteEqual(t, *movie.Palette, *decoded.Palette)

	if err := decoded.Palette.Validate(); err != nil {
		t.Fatalf("round-tripped palette should be valid: %v", err)
	}
}

func TestMovieJSONMalformedPaletteFailsValidation(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name      string
		movieJSON string
	}{
		{
			"incomplete palette object",
			`{"id":1,"palette":{"background":"#0e1116"}}`,
		},
		{
			"malformed color value",
			`{"id":1,"palette":{"background":"#0e1116","surface":"#1a2028","accent":"gold","text":"#f4f6fa"}}`,
		},
	}

	for _, tc := range cases {
		tc := tc

		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			var movie Movie
			if err := json.Unmarshal([]byte(tc.movieJSON), &movie); err != nil {
				t.Fatalf("decode movie: %v", err)
			}

			if movie.Palette == nil {
				t.Fatal("expected palette to be decoded")
			}

			if err := movie.Palette.Validate(); err == nil {
				t.Fatalf("expected invalid palette, got %+v", *movie.Palette)
			}
		})
	}
}

func TestMoviePaletteValidate(t *testing.T) {
	t.Parallel()

	valid := MoviePalette{
		Background: "#0E1116",
		Surface:    "#1a2028",
		Accent:     "#E6B422",
		Text:       "#f4f6fa",
	}

	if err := valid.Validate(); err != nil {
		t.Fatalf("expected valid palette, got %v", err)
	}

	cases := []struct {
		name    string
		palette MoviePalette
	}{
		{"empty", MoviePalette{}},
		{
			"missing background",
			MoviePalette{
				Surface: valid.Surface,
				Accent:  valid.Accent,
				Text:    valid.Text,
			},
		},
		{
			"missing surface",
			MoviePalette{
				Background: valid.Background,
				Accent:     valid.Accent,
				Text:       valid.Text,
			},
		},
		{
			"missing accent",
			MoviePalette{
				Background: valid.Background,
				Surface:    valid.Surface,
				Text:       valid.Text,
			},
		},
		{
			"missing text",
			MoviePalette{
				Background: valid.Background,
				Surface:    valid.Surface,
				Accent:     valid.Accent,
			},
		},
		{
			"missing hash",
			MoviePalette{
				Background: "0e1116",
				Surface:    valid.Surface,
				Accent:     valid.Accent,
				Text:       valid.Text,
			},
		},
		{
			"short hex",
			MoviePalette{
				Background: "#fff",
				Surface:    valid.Surface,
				Accent:     valid.Accent,
				Text:       valid.Text,
			},
		},
		{
			"long hex",
			MoviePalette{
				Background: "#0e11161",
				Surface:    valid.Surface,
				Accent:     valid.Accent,
				Text:       valid.Text,
			},
		},
		{
			"non hex digits",
			MoviePalette{
				Background: "#zzzzzz",
				Surface:    valid.Surface,
				Accent:     valid.Accent,
				Text:       valid.Text,
			},
		},
		{
			"named color",
			MoviePalette{
				Background: "black",
				Surface:    valid.Surface,
				Accent:     valid.Accent,
				Text:       valid.Text,
			},
		},
		{
			"rgb function",
			MoviePalette{
				Background: "rgb(14, 17, 22)",
				Surface:    valid.Surface,
				Accent:     valid.Accent,
				Text:       valid.Text,
			},
		},
		{
			"leading space",
			MoviePalette{
				Background: " #0e1116",
				Surface:    valid.Surface,
				Accent:     valid.Accent,
				Text:       valid.Text,
			},
		},
		{
			"trailing newline",
			MoviePalette{
				Background: "#0e1116\n",
				Surface:    valid.Surface,
				Accent:     valid.Accent,
				Text:       valid.Text,
			},
		},
	}

	for _, tc := range cases {
		tc := tc

		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if err := tc.palette.Validate(); err == nil {
				t.Fatalf("expected validation error for %+v", tc.palette)
			}
		})
	}
}

func TestNeutralMoviePaletteSatisfiesContract(t *testing.T) {
	t.Parallel()

	first := NeutralMoviePalette()

	if err := first.Validate(); err != nil {
		t.Fatalf("neutral palette should be valid: %v", err)
	}

	assertPaletteHex(t, "background", first.Background)
	assertPaletteHex(t, "surface", first.Surface)
	assertPaletteHex(t, "accent", first.Accent)
	assertPaletteHex(t, "text", first.Text)

	second := NeutralMoviePalette()
	assertPaletteEqual(t, first, second)

	// Та же JSON-граница, что используется кэшем Redis.
	movie := Movie{ID: 1, Palette: &first}

	encoded, err := json.Marshal(movie)
	if err != nil {
		t.Fatalf("encode movie with neutral palette: %v", err)
	}

	var decoded Movie
	if err := json.Unmarshal(encoded, &decoded); err != nil {
		t.Fatalf("decode movie with neutral palette: %v", err)
	}

	if decoded.Palette == nil {
		t.Fatal("expected neutral palette to survive JSON round-trip")
	}

	if err := decoded.Palette.Validate(); err != nil {
		t.Fatalf("round-tripped neutral palette should be valid: %v", err)
	}

	assertPaletteEqual(t, first, *decoded.Palette)
}
