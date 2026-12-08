package kinopoisk

// Этот файл фиксирует контракт границы загрузки постеров provider и
// извлечения палитры. Реализация должна предоставить в package kinopoisk
// (файл poster.go):
//
//	const (
//	    maxPosterResponseBytes = ... // жёсткий лимит тела ответа
//	    maxPosterPixels        = ... // лимит суммарного числа пикселей
//	    maxPosterDimension     = ... // лимит ширины/высоты
//	)
//
//	var trustedPosterHosts = map[string]struct{}{ ... }
//
//	func (c *Client) PosterPalette(
//	    ctx context.Context,
//	    rawURL string,
//	) (model.MoviePalette, error)
//
// PosterPalette обязан:
//   - принимать только https и host из trustedPosterHosts (без userinfo и
//     нестандартного порта), повторно проверять каждый redirect hop;
//   - использовать c.httpClient (его Transport и Timeout), не добавлять
//     X-API-KEY/учётные данные provider;
//   - ограничивать тело maxPosterResponseBytes, размеры maxPosterDimension
//     и maxPosterPixels, поддерживать PNG/JPEG;
//   - при любой ошибке возвращать model.NeutralMoviePalette() и non-nil error,
//     никогда не обращаясь к недоверенному адресу.
//
// Тесты используют только in-memory фикстуры и локальный RoundTripper,
// поэтому production allowlist не ослабляется для тестов.

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"image/png"
	"io"
	"math"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"cinema-api/internal/model"
)

// -----------------------------------------------------------------------------
// Stub transport
// -----------------------------------------------------------------------------

// posterStubTransport — локальный RoundTripper, который отдаёт заранее
// подготовленные ответы и записывает все запросы. Реальная сеть не
// используется, поэтому тесты не зависят от provider.
type posterStubTransport struct {
	mu       sync.Mutex
	requests []*http.Request
	handler  func(*http.Request) (*http.Response, error)
}

func (s *posterStubTransport) RoundTrip(
	req *http.Request,
) (*http.Response, error) {

	clone := req.Clone(req.Context())

	s.mu.Lock()
	s.requests = append(s.requests, clone)
	s.mu.Unlock()

	// Отменённый/истёкший контекст не должен приводить к «успешной»
	// загрузке, даже если fixture готова отдать картинку.
	if err := req.Context().Err(); err != nil {
		return nil, err
	}

	if s.handler == nil {
		return nil, errors.New("poster stub: unexpected request")
	}

	return s.handler(req)
}

func (s *posterStubTransport) requestsSnapshot() []*http.Request {
	s.mu.Lock()
	defer s.mu.Unlock()

	return append([]*http.Request(nil), s.requests...)
}

// blockingPosterTransport зависает до отмены контекста запроса. Нужен для
// проверки, что PosterPalette соблюдает Timeout существующего http.Client,
// а не ждёт внешнюю сеть бесконечно.
type blockingPosterTransport struct{}

func (blockingPosterTransport) RoundTrip(
	req *http.Request,
) (*http.Response, error) {

	// Для кастомного RoundTripper http.Client.Timeout исторически
	// закрывает deprecated Request.Cancel, а не контекст; учитываем
	// оба пути, чтобы fixture не зависала на 2 секунды.
	var legacyCancel <-chan struct{}

	if req.Cancel != nil {
		legacyCancel = req.Cancel
	}

	select {
	case <-req.Context().Done():
		return nil, req.Context().Err()
	case <-legacyCancel:
		return nil, context.DeadlineExceeded
	case <-time.After(2 * time.Second):
		return nil, errors.New("poster stub: request blocked")
	}
}

// -----------------------------------------------------------------------------
// Fixtures
// -----------------------------------------------------------------------------

func newPosterTestClient(
	t *testing.T,
	transport http.RoundTripper,
	timeout time.Duration,
) *Client {
	t.Helper()

	if timeout <= 0 {
		timeout = 2 * time.Second
	}

	return NewClient(
		&http.Client{
			Transport: transport,
			Timeout:   timeout,
		},
		"https://api.poiskkino.dev",
		"test-api-key",
	)
}

// mustTrustedPosterHost берёт первый (детерминированный) host из production
// allowlist. Тест никогда не подменяет allowlist и не добавляет loopback.
func mustTrustedPosterHost(t *testing.T) string {
	t.Helper()

	hosts := make([]string, 0, len(trustedPosterHosts))

	for host := range trustedPosterHosts {
		hosts = append(hosts, host)
	}

	if len(hosts) == 0 {
		t.Fatal("trustedPosterHosts must not be empty")
	}

	sort.Strings(hosts)

	return hosts[0]
}

func posterURL(host, path string) string {
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}

	return "https://" + host + path
}

func imageResponse(
	req *http.Request,
	status int,
	contentType string,
	body []byte,
) *http.Response {

	return &http.Response{
		StatusCode:    status,
		Status:        fmt.Sprintf("%d %s", status, http.StatusText(status)),
		Header:        http.Header{"Content-Type": []string{contentType}},
		Body:          io.NopCloser(bytes.NewReader(body)),
		ContentLength: int64(len(body)),
		Request:       req,
	}
}

func imageHandler(
	body []byte,
	contentType string,
) func(*http.Request) (*http.Response, error) {

	return func(req *http.Request) (*http.Response, error) {
		return imageResponse(
			req,
			http.StatusOK,
			contentType,
			body,
		), nil
	}
}

func redirectResponse(
	req *http.Request,
	location string,
) *http.Response {

	return &http.Response{
		StatusCode:    http.StatusFound,
		Status:        "302 Found",
		Header:        http.Header{"Location": []string{location}},
		Body:          http.NoBody,
		ContentLength: 0,
		Request:       req,
	}
}

func solidImage(width, height int, c color.Color) image.Image {
	img := image.NewRGBA(image.Rect(0, 0, width, height))

	draw.Draw(
		img,
		img.Bounds(),
		&image.Uniform{C: c},
		image.Point{},
		draw.Src,
	)

	return img
}

func mustEncodePNG(t *testing.T, img image.Image) []byte {
	t.Helper()

	var buf bytes.Buffer

	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode PNG fixture: %v", err)
	}

	return buf.Bytes()
}

func mustEncodeJPEG(t *testing.T, img image.Image) []byte {
	t.Helper()

	var buf bytes.Buffer

	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 90}); err != nil {
		t.Fatalf("encode JPEG fixture: %v", err)
	}

	return buf.Bytes()
}

// pngHeaderWithSize собирает валидный PNG signature + IHDR без IDAT. Этого
// достаточно, чтобы image.DecodeConfig увидел заявленные размеры и отказал
// по лимиту, не декодируя многомегапиксельное изображение целиком.
func pngHeaderWithSize(width, height uint32) []byte {
	var buf bytes.Buffer

	buf.Write([]byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'})

	data := make([]byte, 13)

	binary.BigEndian.PutUint32(data[0:4], width)
	binary.BigEndian.PutUint32(data[4:8], height)

	data[8] = 8  // bit depth
	data[9] = 2  // truecolour
	data[10] = 0 // compression
	data[11] = 0 // filter
	data[12] = 0 // interlace

	writePNGChunk(&buf, "IHDR", data)

	return buf.Bytes()
}

func writePNGChunk(buf *bytes.Buffer, chunkType string, data []byte) {
	var length [4]byte

	binary.BigEndian.PutUint32(length[:], uint32(len(data)))

	buf.Write(length[:])
	buf.WriteString(chunkType)
	buf.Write(data)

	crc := crc32.NewIEEE()
	_, _ = crc.Write([]byte(chunkType))
	_, _ = crc.Write(data)

	var sum [4]byte

	binary.BigEndian.PutUint32(sum[:], crc.Sum32())

	buf.Write(sum[:])
}

// zeroReader бесконечно отдаёт нули; вместе с io.LimitReader он позволяет
// построить тело нужного размера без выделения большого буфера.
type zeroReader struct{}

func (zeroReader) Read(p []byte) (int, error) {
	for i := range p {
		p[i] = 0
	}

	return len(p), nil
}

// -----------------------------------------------------------------------------
// Palette assertions
// -----------------------------------------------------------------------------

func requireNeutralFallback(
	t *testing.T,
	palette model.MoviePalette,
) {
	t.Helper()

	want := model.NeutralMoviePalette()

	if palette != want {
		t.Fatalf(
			"expected neutral fallback %+v, got %+v",
			want,
			palette,
		)
	}
}

func requireValidReadablePalette(
	t *testing.T,
	palette model.MoviePalette,
) {
	t.Helper()

	if err := palette.Validate(); err != nil {
		t.Fatalf("expected valid palette, got %+v: %v", palette, err)
	}

	for _, background := range []struct {
		name  string
		value string
	}{
		{"background", palette.Background},
		{"surface", palette.Surface},
	} {
		ratio := contrastRatio(t, palette.Text, background.value)

		if ratio < 4.5 {
			t.Fatalf(
				"text %s on %s %s has contrast ratio %.2f, need >= 4.5",
				palette.Text,
				background.name,
				background.value,
				ratio,
			)
		}
	}
}

func hexComponent(t *testing.T, hex string, index int) float64 {
	t.Helper()

	if len(hex) != 7 || hex[0] != '#' {
		t.Fatalf("invalid palette color %q", hex)
	}

	start := 1 + index*2

	value, err := strconv.ParseUint(hex[start:start+2], 16, 8)
	if err != nil {
		t.Fatalf("invalid palette color %q: %v", hex, err)
	}

	return float64(value) / 255
}

func srgbToLinear(channel float64) float64 {
	if channel <= 0.03928 {
		return channel / 12.92
	}

	return math.Pow((channel+0.055)/1.055, 2.4)
}

func relativeLuminance(t *testing.T, hex string) float64 {
	t.Helper()

	r := srgbToLinear(hexComponent(t, hex, 0))
	g := srgbToLinear(hexComponent(t, hex, 1))
	b := srgbToLinear(hexComponent(t, hex, 2))

	return 0.2126*r + 0.7152*g + 0.0722*b
}

func contrastRatio(t *testing.T, a, b string) float64 {
	t.Helper()

	la := relativeLuminance(t, a)
	lb := relativeLuminance(t, b)

	if la < lb {
		la, lb = lb, la
	}

	return (la + 0.05) / (lb + 0.05)
}

// -----------------------------------------------------------------------------
// Supported images and deterministic palettes
// -----------------------------------------------------------------------------

func TestPosterPaletteSupportsTrustedPNGAndJPEG(t *testing.T) {
	t.Parallel()

	host := mustTrustedPosterHost(t)

	fixtures := []struct {
		name        string
		contentType string
		body        []byte
	}{
		{
			"png",
			"image/png",
			mustEncodePNG(
				t,
				solidImage(24, 32, color.RGBA{0x2a, 0x6f, 0x7f, 0xff}),
			),
		},
		{
			"jpeg",
			"image/jpeg",
			mustEncodeJPEG(
				t,
				solidImage(24, 32, color.RGBA{0x7f, 0x2a, 0x3a, 0xff}),
			),
		},
	}

	for _, fixture := range fixtures {
		fixture := fixture

		t.Run(fixture.name, func(t *testing.T) {
			t.Parallel()

			transport := &posterStubTransport{
				handler: imageHandler(fixture.body, fixture.contentType),
			}

			client := newPosterTestClient(t, transport, 2*time.Second)

			palette, err := client.PosterPalette(
				context.Background(),
				posterURL(host, "/posters/"+fixture.name),
			)

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			requireValidReadablePalette(t, palette)

			requests := transport.requestsSnapshot()

			if len(requests) != 1 {
				t.Fatalf("expected 1 poster request, got %d", len(requests))
			}

			req := requests[0]

			if req.Method != http.MethodGet {
				t.Fatalf("expected GET, got %s", req.Method)
			}

			if req.URL.Scheme != "https" {
				t.Fatalf("expected https request, got %q", req.URL.Scheme)
			}

			if req.URL.Host != host {
				t.Fatalf("expected host %q, got %q", host, req.URL.Host)
			}
		})
	}
}

func TestPosterPaletteIsDeterministic(t *testing.T) {
	t.Parallel()

	host := mustTrustedPosterHost(t)

	body := mustEncodePNG(
		t,
		solidImage(32, 32, color.RGBA{0x30, 0x70, 0x30, 0xff}),
	)

	transport := &posterStubTransport{
		handler: imageHandler(body, "image/png"),
	}

	client := newPosterTestClient(t, transport, 2*time.Second)

	first, err := client.PosterPalette(
		context.Background(),
		posterURL(host, "/posters/deterministic.png"),
	)
	if err != nil {
		t.Fatalf("first call failed: %v", err)
	}

	second, err := client.PosterPalette(
		context.Background(),
		posterURL(host, "/posters/deterministic.png"),
	)
	if err != nil {
		t.Fatalf("second call failed: %v", err)
	}

	if first != second {
		t.Fatalf(
			"palette must be deterministic:\nfirst:  %+v\nsecond: %+v",
			first,
			second,
		)
	}
}

func TestPosterPaletteDistinguishesPosterHues(t *testing.T) {
	t.Parallel()

	host := mustTrustedPosterHost(t)

	red := mustEncodePNG(
		t,
		solidImage(24, 24, color.RGBA{0xc0, 0x20, 0x20, 0xff}),
	)
	blue := mustEncodePNG(
		t,
		solidImage(24, 24, color.RGBA{0x20, 0x30, 0xc0, 0xff}),
	)

	transport := &posterStubTransport{
		handler: func(req *http.Request) (*http.Response, error) {
			switch req.URL.Path {
			case "/posters/red.png":
				return imageResponse(req, http.StatusOK, "image/png", red), nil
			case "/posters/blue.png":
				return imageResponse(req, http.StatusOK, "image/png", blue), nil
			default:
				return nil, errors.New("poster stub: unexpected path")
			}
		},
	}

	client := newPosterTestClient(t, transport, 2*time.Second)

	redPalette, err := client.PosterPalette(
		context.Background(),
		posterURL(host, "/posters/red.png"),
	)
	if err != nil {
		t.Fatalf("red palette failed: %v", err)
	}

	bluePalette, err := client.PosterPalette(
		context.Background(),
		posterURL(host, "/posters/blue.png"),
	)
	if err != nil {
		t.Fatalf("blue palette failed: %v", err)
	}

	requireValidReadablePalette(t, redPalette)
	requireValidReadablePalette(t, bluePalette)

	if redPalette == bluePalette {
		t.Fatalf(
			"different poster hues produced the same palette: %+v",
			redPalette,
		)
	}
}

func TestPosterPaletteKeepsTextReadableForLightAndDarkPosters(t *testing.T) {
	t.Parallel()

	host := mustTrustedPosterHost(t)

	fixtures := []struct {
		name string
		c    color.RGBA
	}{
		{"light", color.RGBA{0xf2, 0xf2, 0xf2, 0xff}},
		{"dark", color.RGBA{0x10, 0x10, 0x10, 0xff}},
	}

	for _, fixture := range fixtures {
		fixture := fixture

		t.Run(fixture.name, func(t *testing.T) {
			t.Parallel()

			body := mustEncodePNG(
				t,
				solidImage(24, 24, fixture.c),
			)

			transport := &posterStubTransport{
				handler: imageHandler(body, "image/png"),
			}

			client := newPosterTestClient(t, transport, 2*time.Second)

			palette, err := client.PosterPalette(
				context.Background(),
				posterURL(host, "/posters/"+fixture.name+".png"),
			)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			requireValidReadablePalette(t, palette)
		})
	}
}

// -----------------------------------------------------------------------------
// URL validation
// -----------------------------------------------------------------------------

func TestPosterPaletteRejectsUntrustedURLsWithoutContacting(t *testing.T) {
	t.Parallel()

	host := mustTrustedPosterHost(t)

	cases := []struct {
		name   string
		rawURL string
	}{
		{"empty", ""},
		{"malformed", "https://[::1"},
		{"missing scheme", host + "/posters/x.png"},
		{"http scheme", "http://" + host + "/posters/x.png"},
		{"untrusted host", "https://evil.example/posters/x.png"},
		{"suffix trick", "https://" + host + ".evil.example/posters/x.png"},
		{"prefix trick", "https://evil-" + host + "/posters/x.png"},
		{"non-default port", "https://" + host + ":8443/posters/x.png"},
		{"userinfo", "https://user:pass@" + host + "/posters/x.png"},
		{"userinfo trick", "https://" + host + "@evil.example/posters/x.png"},
		{"loopback", "https://127.0.0.1/posters/x.png"},
		{"javascript", "javascript:alert(1)"},
		{"data", "data:image/png;base64,AAAA"},
	}

	for _, tc := range cases {
		tc := tc

		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			transport := &posterStubTransport{}

			client := newPosterTestClient(t, transport, time.Second)

			palette, err := client.PosterPalette(
				context.Background(),
				tc.rawURL,
			)

			if err == nil {
				t.Fatalf("expected error for %q", tc.rawURL)
			}

			requireNeutralFallback(t, palette)

			if got := len(transport.requestsSnapshot()); got != 0 {
				t.Fatalf(
					"rejected URL %q must not be contacted, got %d requests",
					tc.rawURL,
					got,
				)
			}
		})
	}
}

func TestPosterPaletteRejectsUntrustedRedirectHops(t *testing.T) {
	t.Parallel()

	host := mustTrustedPosterHost(t)

	cases := []struct {
		name     string
		location string
	}{
		{
			"untrusted host",
			"https://evil.example/posters/redirected.png",
		},
		{
			"scheme downgrade",
			"http://" + host + "/posters/redirected.png",
		},
		{
			"non-default port",
			"https://" + host + ":8443/posters/redirected.png",
		},
		{
			"userinfo",
			"https://user:pass@" + host + "/posters/redirected.png",
		},
	}

	for _, tc := range cases {
		tc := tc

		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			redirectedBody := mustEncodePNG(
				t,
				solidImage(16, 16, color.RGBA{0x20, 0x20, 0xa0, 0xff}),
			)

			transport := &posterStubTransport{
				handler: func(req *http.Request) (*http.Response, error) {
					// Если production всё же пошёл на недоверенный
					// адрес, отдаём валидную картинку: тест заметит
					// это по количеству запросов.
					if req.URL.Host != host {
						return imageResponse(
							req,
							http.StatusOK,
							"image/png",
							redirectedBody,
						), nil
					}

					return redirectResponse(req, tc.location), nil
				},
			}

			client := newPosterTestClient(t, transport, time.Second)

			palette, err := client.PosterPalette(
				context.Background(),
				posterURL(host, "/posters/start.png"),
			)

			if err == nil {
				t.Fatal("expected error for rejected redirect")
			}

			requireNeutralFallback(t, palette)

			requests := transport.requestsSnapshot()

			if len(requests) != 1 {
				t.Fatalf(
					"expected only the initial trusted request, got %d requests",
					len(requests),
				)
			}

			if requests[0].URL.Host != host {
				t.Fatalf(
					"initial request must target %q, got %q",
					host,
					requests[0].URL.Host,
				)
			}
		})
	}
}

func TestTrustedPosterHostsAllowlistIsBounded(t *testing.T) {
	t.Parallel()

	if len(trustedPosterHosts) == 0 {
		t.Fatal("trustedPosterHosts must not be empty")
	}

	for host := range trustedPosterHosts {
		if host == "" {
			t.Fatal("trusted poster host must not be empty")
		}

		if strings.ContainsAny(host, "/:@?# ") {
			t.Errorf(
				"trusted poster host %q must be a bare host without scheme, port, path or userinfo",
				host,
			)
		}

		switch {
		case host == "localhost",
			strings.HasSuffix(host, ".localhost"),
			strings.HasSuffix(host, ".local"):
			t.Errorf("trusted poster host %q must not be local", host)

		case host == "127.0.0.1",
			host == "::1",
			host == "[::1]":
			t.Errorf("trusted poster host %q must not be loopback", host)

		case host == "example.com",
			host == "example.org",
			host == "example.net":
			t.Errorf("trusted poster host %q must not be a placeholder", host)
		}
	}
}

// -----------------------------------------------------------------------------
// HTTP and image failures
// -----------------------------------------------------------------------------

func TestPosterPaletteRejectsNonSuccessHTTP(t *testing.T) {
	t.Parallel()

	host := mustTrustedPosterHost(t)

	body := mustEncodePNG(
		t,
		solidImage(16, 16, color.RGBA{0x40, 0x40, 0x40, 0xff}),
	)

	for _, status := range []int{
		http.StatusForbidden,
		http.StatusNotFound,
		http.StatusTooManyRequests,
		http.StatusInternalServerError,
	} {
		status := status

		t.Run(strconv.Itoa(status), func(t *testing.T) {
			t.Parallel()

			transport := &posterStubTransport{
				handler: func(req *http.Request) (*http.Response, error) {
					return imageResponse(
						req,
						status,
						"image/png",
						body,
					), nil
				},
			}

			client := newPosterTestClient(t, transport, time.Second)

			palette, err := client.PosterPalette(
				context.Background(),
				posterURL(host, "/posters/status.png"),
			)

			if err == nil {
				t.Fatalf("expected error for HTTP %d", status)
			}

			requireNeutralFallback(t, palette)
		})
	}
}

func TestPosterPaletteRejectsMalformedOrUnsupportedImages(t *testing.T) {
	t.Parallel()

	host := mustTrustedPosterHost(t)

	validPNG := mustEncodePNG(
		t,
		solidImage(16, 16, color.RGBA{0x50, 0x50, 0x50, 0xff}),
	)

	cases := []struct {
		name        string
		contentType string
		body        []byte
	}{
		{"empty body", "image/png", nil},
		{
			"truncated png",
			"image/png",
			validPNG[:len(validPNG)/2],
		},
		{
			"random bytes",
			"image/png",
			[]byte("this is definitely not an image"),
		},
		{
			"unsupported format",
			"image/bmp",
			[]byte("BM\x00\x00\x00\x00\x00\x00\x00\x00"),
		},
		{
			"html",
			"text/html",
			[]byte("<!doctype html><html></html>"),
		},
	}

	for _, tc := range cases {
		tc := tc

		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			transport := &posterStubTransport{
				handler: imageHandler(tc.body, tc.contentType),
			}

			client := newPosterTestClient(t, transport, time.Second)

			palette, err := client.PosterPalette(
				context.Background(),
				posterURL(host, "/posters/broken"),
			)

			if err == nil {
				t.Fatalf("expected error for %s", tc.name)
			}

			requireNeutralFallback(t, palette)
		})
	}
}

func TestPosterPaletteEnforcesResponseByteLimit(t *testing.T) {
	t.Parallel()

	host := mustTrustedPosterHost(t)

	if maxPosterResponseBytes <= 0 {
		t.Fatalf("maxPosterResponseBytes must be positive, got %d", maxPosterResponseBytes)
	}

	if maxPosterResponseBytes > 32<<20 {
		t.Fatalf(
			"maxPosterResponseBytes = %d is too large to be a bounded limit",
			maxPosterResponseBytes,
		)
	}

	validPNG := mustEncodePNG(
		t,
		solidImage(16, 16, color.RGBA{0x60, 0x20, 0x60, 0xff}),
	)

	if len(validPNG) >= maxPosterResponseBytes {
		t.Fatalf(
			"valid PNG fixture (%d bytes) must be smaller than the response limit %d",
			len(validPNG),
			maxPosterResponseBytes,
		)
	}

	padding := int64(maxPosterResponseBytes) + 1 - int64(len(validPNG))

	body := io.NopCloser(
		io.MultiReader(
			bytes.NewReader(validPNG),
			io.LimitReader(zeroReader{}, padding),
		),
	)

	transport := &posterStubTransport{
		handler: func(req *http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode:    http.StatusOK,
				Status:        "200 OK",
				Header:        http.Header{"Content-Type": []string{"image/png"}},
				Body:          body,
				ContentLength: -1,
				Request:       req,
			}, nil
		},
	}

	client := newPosterTestClient(t, transport, 2*time.Second)

	palette, err := client.PosterPalette(
		context.Background(),
		posterURL(host, "/posters/too-large.png"),
	)

	if err == nil {
		t.Fatal("expected error for a response over the byte limit")
	}

	requireNeutralFallback(t, palette)
}

func TestPosterPaletteEnforcesDecodedSizeLimits(t *testing.T) {
	t.Parallel()

	host := mustTrustedPosterHost(t)

	if maxPosterDimension <= 0 {
		t.Fatalf("maxPosterDimension must be positive, got %d", maxPosterDimension)
	}

	if maxPosterPixels <= 0 {
		t.Fatalf("maxPosterPixels must be positive, got %d", maxPosterPixels)
	}

	cases := []struct {
		name   string
		width  uint32
		height uint32
	}{
		{
			"oversized dimension",
			uint32(maxPosterDimension) + 1,
			1,
		},
	}

	// Пиксельный лимит имеет смысл только если он меньше квадрата
	// максимальной стороны. Иначе любое превышение пикселей уже
	// нарушает лимит стороны.
	maxSide := int64(maxPosterDimension)

	if int64(maxPosterPixels) < maxSide*maxSide {
		pixelHeight := int64(maxPosterPixels)/maxSide + 1

		if pixelHeight <= maxSide {
			cases = append(
				cases,
				struct {
					name   string
					width  uint32
					height uint32
				}{
					"oversized pixel count",
					uint32(maxPosterDimension),
					uint32(pixelHeight),
				},
			)
		}
	}

	for _, tc := range cases {
		tc := tc

		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if tc.width <= uint32(maxPosterDimension) &&
				tc.height <= uint32(maxPosterDimension) &&
				uint64(tc.width)*uint64(tc.height) <= uint64(maxPosterPixels) {
				t.Fatalf(
					"fixture %dx%d does not exceed limits dimension=%d pixels=%d",
					tc.width,
					tc.height,
					maxPosterDimension,
					maxPosterPixels,
				)
			}

			header := pngHeaderWithSize(tc.width, tc.height)

			transport := &posterStubTransport{
				handler: imageHandler(header, "image/png"),
			}

			client := newPosterTestClient(t, transport, 2*time.Second)

			palette, err := client.PosterPalette(
				context.Background(),
				posterURL(host, "/posters/oversized.png"),
			)

			if err == nil {
				t.Fatal("expected error for an image over the decoded size limit")
			}

			requireNeutralFallback(t, palette)
		})
	}
}

// -----------------------------------------------------------------------------
// Cancellation, timeout and credentials
// -----------------------------------------------------------------------------

func TestPosterPaletteHonorsCancellation(t *testing.T) {
	t.Parallel()

	host := mustTrustedPosterHost(t)

	transport := &posterStubTransport{
		handler: func(req *http.Request) (*http.Response, error) {
			<-req.Context().Done()

			return nil, req.Context().Err()
		},
	}

	client := newPosterTestClient(t, transport, 2*time.Second)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	start := time.Now()

	palette, err := client.PosterPalette(
		ctx,
		posterURL(host, "/posters/cancelled.png"),
	)

	elapsed := time.Since(start)

	if err == nil {
		t.Fatal("expected error for a cancelled context")
	}

	if elapsed > time.Second {
		t.Fatalf(
			"poster request ignored the cancelled context: took %s",
			elapsed,
		)
	}

	requireNeutralFallback(t, palette)
}

func TestPosterPaletteHonorsClientTimeout(t *testing.T) {
	t.Parallel()

	host := mustTrustedPosterHost(t)

	client := newPosterTestClient(
		t,
		blockingPosterTransport{},
		20*time.Millisecond,
	)

	start := time.Now()

	palette, err := client.PosterPalette(
		context.Background(),
		posterURL(host, "/posters/slow.png"),
	)

	elapsed := time.Since(start)

	if err == nil {
		t.Fatal("expected error for a timed out request")
	}

	if elapsed > time.Second {
		t.Fatalf(
			"poster request ignored the configured client timeout: took %s",
			elapsed,
		)
	}

	requireNeutralFallback(t, palette)
}

func TestPosterPaletteDoesNotSendProviderCredentials(t *testing.T) {
	t.Parallel()

	host := mustTrustedPosterHost(t)

	body := mustEncodePNG(
		t,
		solidImage(16, 16, color.RGBA{0x40, 0x60, 0x20, 0xff}),
	)

	cases := []struct {
		name   string
		status int
	}{
		{"success", http.StatusOK},
		{"provider error", http.StatusInternalServerError},
	}

	for _, tc := range cases {
		tc := tc

		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			transport := &posterStubTransport{
				handler: func(req *http.Request) (*http.Response, error) {
					return imageResponse(
						req,
						tc.status,
						"image/png",
						body,
					), nil
				},
			}

			client := newPosterTestClient(t, transport, time.Second)

			_, _ = client.PosterPalette(
				context.Background(),
				posterURL(host, "/posters/credentials.png"),
			)

			requests := transport.requestsSnapshot()

			if len(requests) != 1 {
				t.Fatalf("expected 1 poster request, got %d", len(requests))
			}

			for _, header := range []string{
				"X-API-KEY",
				"Authorization",
				"Cookie",
			} {
				if value := requests[0].Header.Get(header); value != "" {
					t.Fatalf(
						"poster request must not carry %s header, got %q",
						header,
						value,
					)
				}
			}
		})
	}
}

// -----------------------------------------------------------------------------
// Neutral fallback
// -----------------------------------------------------------------------------

func TestPosterPaletteFallsBackToNeutralPalette(t *testing.T) {
	t.Parallel()

	host := mustTrustedPosterHost(t)

	validPNG := mustEncodePNG(
		t,
		solidImage(16, 16, color.RGBA{0x70, 0x70, 0x70, 0xff}),
	)

	cases := []struct {
		name    string
		rawURL  string
		handler func(*http.Request) (*http.Response, error)
	}{
		{
			name:   "missing poster URL",
			rawURL: "",
		},
		{
			name:   "malformed image",
			rawURL: posterURL(host, "/posters/malformed.png"),
			handler: imageHandler(
				[]byte("not an image"),
				"image/png",
			),
		},
		{
			name:   "provider error",
			rawURL: posterURL(host, "/posters/unavailable.png"),
			handler: func(req *http.Request) (*http.Response, error) {
				return imageResponse(
					req,
					http.StatusNotFound,
					"image/png",
					validPNG,
				), nil
			},
		},
	}

	for _, tc := range cases {
		tc := tc

		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			transport := &posterStubTransport{handler: tc.handler}

			client := newPosterTestClient(t, transport, time.Second)

			palette, err := client.PosterPalette(
				context.Background(),
				tc.rawURL,
			)

			if err == nil {
				t.Fatal("expected error so the caller can log the fallback reason")
			}

			requireNeutralFallback(t, palette)
		})
	}
}
