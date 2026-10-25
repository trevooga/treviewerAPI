package service

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	_ "image/png" // регистрирует декодер PNG
)

// MediaKind — что загружает пользователь.
type MediaKind string

const (
	MediaAvatar MediaKind = "avatar"
	MediaBanner MediaKind = "banner"
)

// Входной файл не больше 5 МиБ и 4096 пикселей по стороне: этого хватает для
// фото с телефона и не даёт «распаковочной бомбе» съесть память.
const (
	MaxUploadBytes = 5 << 20
	maxInputSide   = 4096
	jpegQuality    = 85
)

type mediaSpec struct {
	width, height int
}

// Аватар — квадрат 256×256, обложка — 1500×500 (3:1).
var mediaSpecs = map[MediaKind]mediaSpec{
	MediaAvatar: {256, 256},
	MediaBanner: {1500, 500},
}

func ParseMediaKind(s string) (MediaKind, error) {
	k := MediaKind(s)
	if _, ok := mediaSpecs[k]; !ok {
		return "", invalid("media kind must be avatar or banner")
	}
	return k, nil
}

// ProcessImage проверяет картинку, обрезает её по пропорциям, уменьшает и
// перекодирует в JPEG. Перекодирование убирает EXIF и любые вложенные данные.
func ProcessImage(data []byte, kind MediaKind) ([]byte, error) {
	spec, ok := mediaSpecs[kind]
	if !ok {
		return nil, invalid("unknown media kind")
	}
	if len(data) == 0 || len(data) > MaxUploadBytes {
		return nil, invalid(fmt.Sprintf("image must be 1 byte to %d MiB", MaxUploadBytes>>20))
	}

	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || (format != "jpeg" && format != "png") {
		return nil, invalid("image must be JPEG or PNG")
	}
	if cfg.Width < 16 || cfg.Height < 16 || cfg.Width > maxInputSide || cfg.Height > maxInputSide {
		return nil, invalid(fmt.Sprintf("image sides must be 16-%d pixels", maxInputSide))
	}

	src, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, invalid("image is corrupted")
	}

	dst := resizeCover(src, spec.width, spec.height)

	var out bytes.Buffer
	if err := jpeg.Encode(&out, dst, &jpeg.Options{Quality: jpegQuality}); err != nil {
		return nil, fmt.Errorf("encode image: %w", err)
	}
	return out.Bytes(), nil
}

// resizeCover вырезает из центра область нужных пропорций и уменьшает её усреднением пикселей.
// Маленькие картинки не растягиваются сверх исходного размера.
func resizeCover(src image.Image, maxW, maxH int) *image.RGBA {
	b := src.Bounds()
	crop := centerCrop(b, maxW, maxH)

	w, h := maxW, maxH
	if crop.Dx() < w {
		w, h = crop.Dx(), crop.Dx()*maxH/maxW
	}
	if h < 1 {
		h = 1
	}

	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		y0 := crop.Min.Y + y*crop.Dy()/h
		y1 := max(crop.Min.Y+(y+1)*crop.Dy()/h, y0+1)
		for x := 0; x < w; x++ {
			x0 := crop.Min.X + x*crop.Dx()/w
			x1 := max(crop.Min.X+(x+1)*crop.Dx()/w, x0+1)
			dst.SetRGBA(x, y, averageArea(src, x0, y0, x1, y1))
		}
	}
	return dst
}

func centerCrop(b image.Rectangle, ratioW, ratioH int) image.Rectangle {
	w, h := b.Dx(), b.Dy()
	if w*ratioH > h*ratioW {
		cw := h * ratioW / ratioH
		x := b.Min.X + (w-cw)/2
		return image.Rect(x, b.Min.Y, x+cw, b.Max.Y)
	}
	ch := w * ratioH / ratioW
	y := b.Min.Y + (h-ch)/2
	return image.Rect(b.Min.X, y, b.Max.X, y+ch)
}

func averageArea(src image.Image, x0, y0, x1, y1 int) color.RGBA {
	var r, g, b, n uint64
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			cr, cg, cb, _ := src.At(x, y).RGBA()
			r += uint64(cr)
			g += uint64(cg)
			b += uint64(cb)
			n++
		}
	}
	return color.RGBA{
		R: uint8(r / n >> 8),
		G: uint8(g / n >> 8),
		B: uint8(b / n >> 8),
		A: 255,
	}
}
