package handler

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"testing"
	"time"

	"cinema-api/internal/client/kinopoisk"
	"cinema-api/internal/model"
	"cinema-api/internal/repository"
	"cinema-api/internal/service"
)

// profileBannerMaxBytes совпадает с текущей верхней границей bounded-декодера
// сохранённых картинок. Байты сверх неё обязаны отвергаться до декодирования.
const profileBannerMaxBytes = 8 << 20

// encodeProfileBannerPNG строит маленький валидный PNG, который проходит
// тот же декодер, что и настоящая сохранённая обложка.
func encodeProfileBannerPNG(t *testing.T, width, height int) []byte {
	t.Helper()

	return encodeProfileBannerPNGColor(t, width, height, color.NRGBA{
		R: 0x14,
		G: 0x50,
		B: 0xa0,
		A: 0xff,
	})
}

// encodeProfileBannerPNGColor позволяет построить обложку заданного цвета,
// чтобы проверить, что палитра действительно зависит от сохранённых байтов.
func encodeProfileBannerPNGColor(
	t *testing.T,
	width, height int,
	pixel color.NRGBA,
) []byte {
	t.Helper()

	img := image.NewNRGBA(image.Rect(0, 0, width, height))

	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			img.SetNRGBA(x, y, pixel)
		}
	}

	var buf bytes.Buffer

	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode banner PNG: %v", err)
	}

	return buf.Bytes()
}

// marshalProfileResponse возвращает JSON-объект ответа, чтобы проверять
// наличие необязательных полей ровно так, как это увидит клиент.
func marshalProfileResponse(t *testing.T, out profileResponse) map[string]json.RawMessage {
	t.Helper()

	data, err := json.Marshal(out)
	if err != nil {
		t.Fatalf("marshal profile response: %v", err)
	}

	var fields map[string]json.RawMessage

	if err := json.Unmarshal(data, &fields); err != nil {
		t.Fatalf("unmarshal profile response: %v", err)
	}

	return fields
}

func requireField(t *testing.T, fields map[string]json.RawMessage, name string) {
	t.Helper()

	if _, ok := fields[name]; !ok {
		t.Fatalf("expected field %q in %v", name, fields)
	}
}

func requireNoField(t *testing.T, fields map[string]json.RawMessage, name string) {
	t.Helper()

	if _, ok := fields[name]; ok {
		t.Fatalf("unexpected field %q in %v", name, fields)
	}
}

// TestProfileBannerPaletteFromStoredBanner проверяет production-деривацию
// палитры из сохранённых байтов и сериализацию профиля в обоих вариантах:
// публичном и владельческом.
func TestProfileBannerPaletteFromStoredBanner(t *testing.T) {
	palette, err := kinopoisk.PosterPaletteFromBytes(
		encodeProfileBannerPNG(t, 24, 16),
	)
	if err != nil {
		t.Fatalf("PosterPaletteFromBytes: %v", err)
	}

	if err := palette.Validate(); err != nil {
		t.Fatalf("derived palette is invalid: %v", err)
	}

	if palette == model.NeutralMoviePalette() {
		t.Fatal("expected a palette derived from the banner, got neutral palette")
	}

	bannerAt := time.Unix(1_700_000_000, 0).UTC()
	avatarAt := time.Unix(1_690_000_000, 0).UTC()

	view := service.ProfileView{
		Profile: repository.Profile{
			ID:            42,
			DisplayName:   "Кинотеатр",
			MessagePolicy: service.PolicyFriends,
			AvatarAt:      &avatarAt,
			BannerAt:      &bannerAt,
		},
		BannerPalette: &palette,
	}

	wantBanner := fmt.Sprintf(
		"/api/v1/users/42/banner?v=%d",
		bannerAt.Unix(),
	)
	wantAvatar := fmt.Sprintf(
		"/api/v1/users/42/avatar?v=%d",
		avatarAt.Unix(),
	)

	for _, own := range []bool{true, false} {
		own := own

		name := "public"
		if own {
			name = "owner"
		}

		t.Run(name, func(t *testing.T) {
			out := toProfileResponse(view, own)

			if out.ID != 42 || out.DisplayName != "Кинотеатр" {
				t.Fatalf("unexpected identity: %+v", out)
			}

			if out.BannerURL != wantBanner {
				t.Fatalf("banner_url = %q, want %q", out.BannerURL, wantBanner)
			}

			if out.AvatarURL != wantAvatar {
				t.Fatalf("avatar_url = %q, want %q", out.AvatarURL, wantAvatar)
			}

			if out.BannerPalette == nil {
				t.Fatal("expected banner_palette for a valid stored banner")
			}

			if *out.BannerPalette != palette {
				t.Fatalf(
					"banner_palette = %+v, want %+v",
					*out.BannerPalette,
					palette,
				)
			}

			if out.HasKeys || out.CanMessage || out.IsFriend {
				t.Fatalf("unexpected access flags: %+v", out)
			}

			if own {
				if out.MessagePolicy != service.PolicyFriends {
					t.Fatalf(
						"owner message_policy = %q",
						out.MessagePolicy,
					)
				}
			} else if out.MessagePolicy != "" {
				t.Fatalf(
					"public profile must not expose message_policy: %q",
					out.MessagePolicy,
				)
			}

			fields := marshalProfileResponse(t, out)

			requireField(t, fields, "banner_url")
			requireField(t, fields, "banner_palette")

			var jsonPalette model.MoviePalette

			if err := json.Unmarshal(fields["banner_palette"], &jsonPalette); err != nil {
				t.Fatalf("unmarshal banner_palette: %v", err)
			}

			if jsonPalette != palette {
				t.Fatalf("JSON banner_palette = %+v, want %+v", jsonPalette, palette)
			}

			if err := jsonPalette.Validate(); err != nil {
				t.Fatalf("JSON banner_palette is invalid: %v", err)
			}

			if own {
				requireField(t, fields, "message_policy")
			} else {
				requireNoField(t, fields, "message_policy")
			}
		})
	}
}

// TestProfileBannerPaletteDependsOnStoredBytes проверяет, что production-
// деривация использует именно байты сохранённой обложки: разные картинки
// дают разные валидные палитры, а не фиксированную нейтральную.
func TestProfileBannerPaletteDependsOnStoredBytes(t *testing.T) {
	cases := []struct {
		name  string
		pixel color.NRGBA
	}{
		{name: "blue", pixel: color.NRGBA{R: 0x14, G: 0x50, B: 0xa0, A: 0xff}},
		{name: "red", pixel: color.NRGBA{R: 0xc0, G: 0x20, B: 0x18, A: 0xff}},
		{name: "green", pixel: color.NRGBA{R: 0x18, G: 0x90, B: 0x40, A: 0xff}},
	}

	seen := make(map[model.MoviePalette]string, len(cases))

	for _, tc := range cases {
		tc := tc

		t.Run(tc.name, func(t *testing.T) {
			palette, err := kinopoisk.PosterPaletteFromBytes(
				encodeProfileBannerPNGColor(t, 24, 16, tc.pixel),
			)
			if err != nil {
				t.Fatalf("PosterPaletteFromBytes: %v", err)
			}

			if err := palette.Validate(); err != nil {
				t.Fatalf("derived palette is invalid: %v", err)
			}

			if palette == model.NeutralMoviePalette() {
				t.Fatal("expected a palette derived from stored bytes, got neutral palette")
			}

			if other, ok := seen[palette]; ok {
				t.Fatalf(
					"palette %+v repeated for %q and %q",
					palette,
					other,
					tc.name,
				)
			}

			seen[palette] = tc.name
		})
	}
}

// TestProfileBannerPaletteOptional проверяет, что отсутствие обложки или
// непригодная палитра только опускают необязательное поле и не стирают уже
// выданный banner_url.
func TestProfileBannerPaletteOptional(t *testing.T) {
	bannerAt := time.Unix(1_700_000_000, 0).UTC()

	invalid := model.MoviePalette{
		Background: "not-a-color",
		Surface:    "#1a2028",
		Accent:     "#e6b422",
		Text:       "#f4f6fa",
	}

	cases := []struct {
		name       string
		bannerAt   *time.Time
		palette    *model.MoviePalette
		wantBanner bool
	}{
		{
			name:       "absent banner drops palette",
			bannerAt:   nil,
			palette:    ptrPalette(model.NeutralMoviePalette()),
			wantBanner: false,
		},
		{
			name:       "missing palette keeps banner",
			bannerAt:   &bannerAt,
			palette:    nil,
			wantBanner: true,
		},
		{
			name:       "invalid palette keeps banner",
			bannerAt:   &bannerAt,
			palette:    &invalid,
			wantBanner: true,
		},
	}

	view := service.ProfileView{
		Profile: repository.Profile{
			ID:            7,
			DisplayName:   "Профиль",
			MessagePolicy: service.PolicyAll,
		},
	}

	for _, own := range []bool{true, false} {
		own := own

		variant := "public"
		if own {
			variant = "owner"
		}

		for _, tc := range cases {
			tc := tc

			t.Run(variant+"/"+tc.name, func(t *testing.T) {
				current := view
				current.BannerAt = tc.bannerAt
				current.BannerPalette = tc.palette

				out := toProfileResponse(current, own)

				if out.BannerPalette != nil {
					t.Fatalf("expected palette to be omitted, got %+v", *out.BannerPalette)
				}

				fields := marshalProfileResponse(t, out)

				requireNoField(t, fields, "banner_palette")

				if own {
					requireField(t, fields, "message_policy")
				} else {
					requireNoField(t, fields, "message_policy")
				}

				if tc.wantBanner {
					wantBanner := fmt.Sprintf(
						"/api/v1/users/7/banner?v=%d",
						bannerAt.Unix(),
					)
					if out.BannerURL != wantBanner {
						t.Fatalf(
							"banner_url = %q, want %q",
							out.BannerURL,
							wantBanner,
						)
					}
					requireField(t, fields, "banner_url")
				} else if out.BannerURL != "" {
					t.Fatalf("expected empty banner_url, got %q", out.BannerURL)
				}
			})
		}
	}
}

// TestProfileBannerPaletteRejectsUnusableBytes покрывает пустые,
// malformed, обрезанные и превышающие лимиты байты сохранённой обложки.
func TestProfileBannerPaletteRejectsUnusableBytes(t *testing.T) {
	valid := encodeProfileBannerPNG(t, 16, 16)

	tooWide := encodeProfileBannerPNG(t, 3001, 1)

	tooManyBytes := make([]byte, profileBannerMaxBytes+1)

	cases := []struct {
		name string
		data []byte
	}{
		{name: "empty", data: nil},
		{name: "not an image", data: []byte("this is not an image")},
		{name: "truncated png", data: valid[:16]},
		{name: "byte limit", data: tooManyBytes},
		{name: "dimension limit", data: tooWide},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			palette, err := kinopoisk.PosterPaletteFromBytes(tc.data)
			if err == nil {
				t.Fatalf("expected an error, got palette %+v", palette)
			}
		})
	}

	// Даже когда палитру получить нельзя, существующий banner_url остаётся
	// в ответе: сервис просто оставляет BannerPalette равным nil.
	bannerAt := time.Unix(1_700_000_001, 0).UTC()

	out := toProfileResponse(service.ProfileView{
		Profile: repository.Profile{
			ID:          9,
			DisplayName: "Без палитры",
			BannerAt:    &bannerAt,
		},
	}, false)

	if out.BannerURL == "" {
		t.Fatal("unavailable palette must not remove banner_url")
	}

	fields := marshalProfileResponse(t, out)

	requireField(t, fields, "banner_url")
	requireNoField(t, fields, "banner_palette")
}

func ptrPalette(p model.MoviePalette) *model.MoviePalette {
	return &p
}
