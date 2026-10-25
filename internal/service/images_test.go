package service

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"testing"
)

func encodePNG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, color.RGBA{uint8(x), uint8(y), 128, 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestProcessImageShrinksLargeAvatar(t *testing.T) {
	out, err := ProcessImage(encodePNG(t, 1920, 1080), MediaAvatar)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := jpeg.DecodeConfig(bytes.NewReader(out))
	if err != nil {
		t.Fatalf("output must be JPEG: %v", err)
	}
	if cfg.Width != 256 || cfg.Height != 256 {
		t.Fatalf("avatar = %dx%d, want 256x256", cfg.Width, cfg.Height)
	}
}

func TestProcessImageCropsBannerTo3x1(t *testing.T) {
	out, err := ProcessImage(encodePNG(t, 2000, 2000), MediaBanner)
	if err != nil {
		t.Fatal(err)
	}
	cfg, _ := jpeg.DecodeConfig(bytes.NewReader(out))
	if cfg.Width != 1500 || cfg.Height != 500 {
		t.Fatalf("banner = %dx%d, want 1500x500", cfg.Width, cfg.Height)
	}
}

func TestProcessImageDoesNotUpscale(t *testing.T) {
	out, err := ProcessImage(encodePNG(t, 100, 100), MediaAvatar)
	if err != nil {
		t.Fatal(err)
	}
	cfg, _ := jpeg.DecodeConfig(bytes.NewReader(out))
	if cfg.Width != 100 || cfg.Height != 100 {
		t.Fatalf("small avatar = %dx%d, want 100x100", cfg.Width, cfg.Height)
	}
}

func TestProcessImageRejectsBadInput(t *testing.T) {
	cases := map[string][]byte{
		"not an image": []byte("<svg onload=alert(1)>"),
		"too small":    encodePNG(t, 8, 8),
		"too large":    encodePNG(t, 4097, 16),
		"empty":        nil,
	}
	for name, data := range cases {
		if _, err := ProcessImage(data, MediaAvatar); !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("%s: err = %v, want ErrInvalidInput", name, err)
		}
	}
}
