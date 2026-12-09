package kinopoisk

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"math"
	"net/http"
	"net/url"
	"strings"
	"time"

	"cinema-api/internal/model"
)

// Параметры загрузки и разбора постеров.
//
// Значения намеренно небольшие: палитра не требует полного качества
// постера, а provider не должен превращаться в открытый прокси картинок.
const (
	// maxPosterResponseBytes ограничивает тело ответа даже при
	// отсутствующем или заведомо неверном Content-Length.
	maxPosterResponseBytes = 8 << 20

	// maxPosterDimension ограничивает каждую сторону изображения.
	maxPosterDimension = 3000

	// maxPosterPixels ограничивает суммарное число пикселей, которые
	// декодер может выделить в памяти.
	maxPosterPixels = 4_000_000

	// posterRequestTimeout — короткий собственный дедлайн загрузки.
	// Он не отменяет более строгий Timeout существующего http.Client.
	posterRequestTimeout = 4 * time.Second

	// maxPosterRedirects ограничивает цепочку редиректов. Каждый hop
	// повторно проверяется тем же allowlist.
	maxPosterRedirects = 3

	// posterSampleLimit ограничивает число пикселей, участвующих в
	// построении палитры, независимо от размера изображения.
	posterSampleLimit = 4096

	// Минимальные коэффициенты контраста WCAG для текста и акцента.
	posterMinTextContrast   = 4.5
	posterMinAccentContrast = 3.0
)

// trustedPosterHosts — фиксированный allowlist хостов изображений,
// которые используются provider. Список намеренно точный: сравнение идёт
// по всему хосту, без суффиксов, подстановочных знаков и портов.
var trustedPosterHosts = map[string]struct{}{
	"avatars.mds.yandex.net": {},
	"image.tmdb.org":         {},
	"st.kp.yandex.net":       {},
}

var (
	errPosterURLRejected      = errors.New("poster URL is not a trusted provider image URL")
	errPosterResponseTooLarge = errors.New("poster response exceeds the byte limit")
	errPosterImageTooLarge    = errors.New("poster image exceeds the decoded size limit")
)

// PosterPalette загружает постер по доверенному provider-URL и строит из
// него компактную детерминированную палитру.
//
// Метод никогда не ходит на произвольные адреса: разрешены только HTTPS,
// точный allowlist хостов, стандартный порт 443, отсутствие userinfo и
// повторная проверка каждого редиректа. Запрос использует Transport и
// Timeout существующего http.Client, но не добавляет X-API-KEY или иные
// учётные данные provider. При любой ошибке возвращается нейтральная
// палитра вместе с ошибкой, чтобы вызывающий код мог залогировать причину.
func (c *Client) PosterPalette(
	ctx context.Context,
	rawURL string,
) (model.MoviePalette, error) {

	fallback := model.NeutralMoviePalette()

	if c == nil || c.httpClient == nil {
		return fallback, errors.New(
			"kinopoisk: poster palette: HTTP client is not configured",
		)
	}

	if ctx == nil {
		ctx = context.Background()
	}

	if err := ctx.Err(); err != nil {
		return fallback, fmt.Errorf(
			"kinopoisk: poster palette: context is done: %w",
			err,
		)
	}

	posterURL, err := parseTrustedPosterURL(rawURL)
	if err != nil {
		return fallback, fmt.Errorf(
			"kinopoisk: poster palette: %w",
			err,
		)
	}

	requestCtx, cancel := context.WithTimeout(
		ctx,
		posterRequestTimeout,
	)
	defer cancel()

	req, err := http.NewRequestWithContext(
		requestCtx,
		http.MethodGet,
		posterURL.String(),
		nil,
	)
	if err != nil {
		return fallback, fmt.Errorf(
			"kinopoisk: create poster request: %w",
			err,
		)
	}

	// Только формат ответа. Никаких provider-заголовков и cookies.
	req.Header.Set(
		"Accept",
		"image/png, image/jpeg;q=0.9",
	)

	// Собираем отдельный клиент, чтобы не менять общий CheckRedirect/Jar.
	// Transport и Timeout остаются прежними, поэтому действует
	// существующая политика таймаутов и ограничений транспорта.
	httpClient := &http.Client{
		Transport: c.httpClient.Transport,
		Timeout:   c.httpClient.Timeout,
		CheckRedirect: trustedPosterRedirect(
			c.httpClient.CheckRedirect,
		),
	}

	resp, err := httpClient.Do(req)

	if resp != nil && resp.Body != nil {
		defer resp.Body.Close()
	}

	if err != nil {
		return fallback, fmt.Errorf(
			"kinopoisk: fetch poster: %w",
			err,
		)
	}

	if resp.StatusCode != http.StatusOK {
		return fallback, fmt.Errorf(
			"kinopoisk: fetch poster: unexpected status %d",
			resp.StatusCode,
		)
	}

	if resp.Body == nil {
		return fallback, errors.New(
			"kinopoisk: fetch poster: response has no body",
		)
	}

	if resp.ContentLength > int64(maxPosterResponseBytes) {
		return fallback, errPosterResponseTooLarge
	}

	body, err := readBoundedPosterBody(resp.Body)
	if err != nil {
		return fallback, err
	}

	return PosterPaletteFromBytes(body)
}

// PosterPaletteFromBytes строит палитру из уже доступных байтов изображения,
// например из сохранённого баннера профиля. Метод не выполняет сетевых
// запросов: он использует те же ограничения на размер тела, стороны и число
// пикселей, а также тот же декодер PNG/JPEG и проверку читаемости контраста,
// что и загрузка постера. При ошибке возвращается нейтральная палитра вместе
// с ошибкой, поэтому вызывающий код отличает отвергнутые или неразборчивые
// байты от валидной палитры.
func PosterPaletteFromBytes(
	data []byte,
) (model.MoviePalette, error) {

	fallback := model.NeutralMoviePalette()

	// Пустые байты заведомо не являются изображением. Проверка до
	// декодера сохраняет контракт сетевого пути: вызывающий код получает
	// нейтральную палитру и ошибку, поэтому пустой ввод нельзя спутать с
	// валидной палитрой.
	if len(data) == 0 {
		return fallback, errors.New(
			"kinopoisk: poster palette: image bytes are empty",
		)
	}

	if posterBytesExceedLimit(data) {
		return fallback, errPosterResponseTooLarge
	}

	img, err := decodePosterImage(data)
	if err != nil {
		return fallback, err
	}

	palette, err := paletteFromImage(img)
	if err != nil {
		return fallback, err
	}

	if err := palette.Validate(); err != nil {
		return fallback, fmt.Errorf(
			"kinopoisk: generated poster palette is invalid: %w",
			err,
		)
	}

	return palette, nil
}

// PosterPaletteForPoster строит палитру из постера, который уже пришёл в
// provider-модели. Preview предпочтительнее полного изображения, потому что
// уменьшает трафик; при его недоступности используется основной URL.
//
// Оба кандидата проходят ту же проверку доверенного provider-URL, поэтому
// метод не может обратиться к произвольному адресу из ответа API.
func (c *Client) PosterPaletteForPoster(
	ctx context.Context,
	poster *model.Poster,
) (model.MoviePalette, error) {

	fallback := model.NeutralMoviePalette()

	if poster == nil {
		return fallback, errors.New(
			"kinopoisk: poster palette: poster is absent",
		)
	}

	if ctx == nil {
		ctx = context.Background()
	}

	// Общий бюджет на попытки preview и полного постера: даже два
	// кандидата не должны растягивать запрос за пределы короткого дедлайна.
	budgetCtx, cancel := context.WithTimeout(
		ctx,
		posterRequestTimeout,
	)
	defer cancel()

	candidates := []string{
		poster.PreviewURL,
		poster.URL,
	}

	var lastErr error

	for _, rawURL := range candidates {
		if rawURL == "" {
			continue
		}

		if _, err := parseTrustedPosterURL(rawURL); err != nil {
			lastErr = err
			continue
		}

		palette, err := c.PosterPalette(budgetCtx, rawURL)
		if err == nil {
			return palette, nil
		}

		lastErr = err

		if budgetCtx.Err() != nil {
			break
		}
	}

	if lastErr == nil {
		lastErr = fmt.Errorf(
			"%w: poster has no image URL",
			errPosterURLRejected,
		)
	}

	return fallback, lastErr
}

// -----------------------------------------------------------------------------
// URL policy
// -----------------------------------------------------------------------------

// parseTrustedPosterURL проверяет исходный URL до любого сетевого запроса.
func parseTrustedPosterURL(rawURL string) (*url.URL, error) {
	rawURL = strings.TrimSpace(rawURL)

	if rawURL == "" {
		return nil, fmt.Errorf("%w: empty URL", errPosterURLRejected)
	}

	parsed, err := url.Parse(rawURL)
	if err != nil {
		return nil, fmt.Errorf(
			"%w: %v",
			errPosterURLRejected,
			err,
		)
	}

	if err := validatePosterURL(parsed); err != nil {
		return nil, err
	}

	return parsed, nil
}

// validatePosterURL применяет политику provider к одному URL. Она же
// вызывается для каждого redirect hop.
func validatePosterURL(parsed *url.URL) error {
	if parsed == nil {
		return fmt.Errorf("%w: empty URL", errPosterURLRejected)
	}

	if parsed.Scheme != "https" {
		return fmt.Errorf(
			"%w: scheme must be https, got %q",
			errPosterURLRejected,
			parsed.Scheme,
		)
	}

	if parsed.User != nil {
		return fmt.Errorf(
			"%w: userinfo is not allowed",
			errPosterURLRejected,
		)
	}

	port := parsed.Port()
	if port != "" && port != "443" {
		return fmt.Errorf(
			"%w: only the default HTTPS port is allowed, got %q",
			errPosterURLRejected,
			port,
		)
	}

	// Запрещаем формы вида "host:" и IPv6-литералы: в allowlist только
	// обычные DNS-имена.
	if parsed.Host != parsed.Hostname() && port != "443" {
		return fmt.Errorf(
			"%w: explicit non-default host form is not allowed",
			errPosterURLRejected,
		)
	}

	host := strings.ToLower(parsed.Hostname())

	if host == "" || strings.ContainsAny(host, "/:@?# ") {
		return fmt.Errorf(
			"%w: invalid host %q",
			errPosterURLRejected,
			host,
		)
	}

	if _, ok := trustedPosterHosts[host]; !ok {
		return fmt.Errorf(
			"%w: host %q is not allowed",
			errPosterURLRejected,
			host,
		)
	}

	return nil
}

// trustedPosterRedirect возвращает CheckRedirect, который сохраняет более
// строгую политику исходного клиента, если она задана, и затем повторно
// проверяет каждый redirect hop по provider allowlist.
func trustedPosterRedirect(
	existing func(*http.Request, []*http.Request) error,
) func(*http.Request, []*http.Request) error {

	return func(
		req *http.Request,
		via []*http.Request,
	) error {

		if req == nil || req.URL == nil {
			return fmt.Errorf(
				"%w: redirect has no URL",
				errPosterURLRejected,
			)
		}

		if existing != nil {
			if err := existing(req, via); err != nil {
				return err
			}
		}

		if len(via) >= maxPosterRedirects {
			return fmt.Errorf(
				"kinopoisk: poster redirect limit exceeded",
			)
		}

		return validatePosterURL(req.URL)
	}
}

// -----------------------------------------------------------------------------
// Bounded response and image decoding
// -----------------------------------------------------------------------------

// readBoundedPosterBody читает не больше maxPosterResponseBytes+1 байт,
// поэтому некорректный Content-Length не позволяет обойти лимит.
func readBoundedPosterBody(reader io.Reader) ([]byte, error) {
	body, err := io.ReadAll(
		io.LimitReader(
			reader,
			int64(maxPosterResponseBytes)+1,
		),
	)
	if err != nil {
		return nil, fmt.Errorf(
			"kinopoisk: read poster response: %w",
			err,
		)
	}

	if posterBytesExceedLimit(body) {
		return nil, errPosterResponseTooLarge
	}

	return body, nil
}

// posterBytesExceedLimit проверяет общий лимит байтов изображения. Сетевая
// загрузка и декодирование уже доступных байтов используют одну функцию,
// поэтому лимит нельзя ослабить в одном из путей.
func posterBytesExceedLimit(data []byte) bool {
	return len(data) > maxPosterResponseBytes
}

// decodePosterImage проверяет формат и размеры по заголовку до полного
// декодирования, затем декодирует только поддержанные PNG/JPEG.
func decodePosterImage(body []byte) (image.Image, error) {
	if len(body) == 0 {
		return nil, errors.New(
			"kinopoisk: poster response is empty",
		)
	}

	config, format, err := image.DecodeConfig(
		bytes.NewReader(body),
	)
	if err != nil {
		return nil, fmt.Errorf(
			"kinopoisk: decode poster header: %w",
			err,
		)
	}

	if format != "png" && format != "jpeg" {
		return nil, fmt.Errorf(
			"kinopoisk: unsupported poster format %q",
			format,
		)
	}

	if config.Width <= 0 || config.Height <= 0 {
		return nil, errors.New(
			"kinopoisk: poster has invalid dimensions",
		)
	}

	if config.Width > maxPosterDimension ||
		config.Height > maxPosterDimension {

		return nil, errPosterImageTooLarge
	}

	pixels := int64(config.Width) * int64(config.Height)

	if pixels > int64(maxPosterPixels) {
		return nil, errPosterImageTooLarge
	}

	img, decodedFormat, err := image.Decode(
		bytes.NewReader(body),
	)
	if err != nil {
		return nil, fmt.Errorf(
			"kinopoisk: decode poster image: %w",
			err,
		)
	}

	if decodedFormat != format {
		return nil, fmt.Errorf(
			"kinopoisk: poster format changed while decoding: %q -> %q",
			format,
			decodedFormat,
		)
	}

	bounds := img.Bounds()

	if bounds.Dx() <= 0 || bounds.Dy() <= 0 {
		return nil, errors.New(
			"kinopoisk: poster has empty bounds",
		)
	}

	if bounds.Dx() > maxPosterDimension ||
		bounds.Dy() > maxPosterDimension ||
		int64(bounds.Dx())*int64(bounds.Dy()) > int64(maxPosterPixels) {

		return nil, errPosterImageTooLarge
	}

	return img, nil
}

// -----------------------------------------------------------------------------
// Palette
// -----------------------------------------------------------------------------

type posterColorBucket struct {
	count int
	r     uint64
	g     uint64
	b     uint64
}

// dominantPosterColor выбирает доминирующий цвет ограниченной выборкой.
//
// Квантование по 4 бита на канал даёт стабильные группы. При равном
// количестве пикселей побеждает меньший ключ, поэтому результат не зависит
// от порядка обхода map.
func dominantPosterColor(
	img image.Image,
) (color.RGBA, bool) {

	bounds := img.Bounds()
	width := bounds.Dx()
	height := bounds.Dy()

	if width <= 0 || height <= 0 {
		return color.RGBA{}, false
	}

	step := 1
	totalPixels := width * height

	if totalPixels > posterSampleLimit {
		step = int(
			math.Ceil(
				math.Sqrt(
					float64(totalPixels) /
						float64(posterSampleLimit),
				),
			),
		)

		if step < 1 {
			step = 1
		}
	}

	buckets := make(
		map[int]*posterColorBucket,
		512,
	)

	for y := bounds.Min.Y; y < bounds.Max.Y; y += step {
		for x := bounds.Min.X; x < bounds.Max.X; x += step {
			pixel := color.NRGBAModel.Convert(
				img.At(x, y),
			).(color.NRGBA)

			if pixel.A < 0x80 {
				continue
			}

			key := int(pixel.R>>4)<<8 |
				int(pixel.G>>4)<<4 |
				int(pixel.B>>4)

			bucket := buckets[key]

			if bucket == nil {
				bucket = &posterColorBucket{}
				buckets[key] = bucket
			}

			bucket.count++
			bucket.r += uint64(pixel.R)
			bucket.g += uint64(pixel.G)
			bucket.b += uint64(pixel.B)
		}
	}

	var best *posterColorBucket
	bestKey := -1

	for key, bucket := range buckets {
		if best == nil ||
			bucket.count > best.count ||
			(bucket.count == best.count && key < bestKey) {

			best = bucket
			bestKey = key
		}
	}

	if best == nil || best.count == 0 {
		return color.RGBA{}, false
	}

	count := uint64(best.count)

	return color.RGBA{
		R: uint8(best.r / count),
		G: uint8(best.g / count),
		B: uint8(best.b / count),
		A: 0xff,
	}, true
}

// paletteFromImage строит читаемую палитру: фон и поверхность всегда
// достаточно тёмные для светлого текста, а акцент сохраняет оттенок постера
// и проверяется на контраст с поверхностью.
func paletteFromImage(
	img image.Image,
) (model.MoviePalette, error) {

	dominant, ok := dominantPosterColor(img)

	if !ok {
		return model.NeutralMoviePalette(), errors.New(
			"kinopoisk: poster has no usable pixels",
		)
	}

	luminance := clampUnit(
		posterRelativeLuminance(dominant),
	)

	// Светлый постер даёт чуть более светлый (но всё ещё тёмный) фон;
	// тёмный — более глубокий. Диапазон 0x20..0x30 гарантирует контраст
	// со светлым текстом с большим запасом.
	backgroundMax := 0x20 + int(
		math.Round(luminance*0x10),
	)

	background := scaleColorToMax(
		dominant,
		backgroundMax,
	)
	surface := scaleColorToMax(
		dominant,
		backgroundMax+0x14,
	)

	text := color.RGBA{
		R: 0xf4,
		G: 0xf6,
		B: 0xfa,
		A: 0xff,
	}

	background = darkenForContrast(background, text)
	surface = darkenForContrast(surface, text)

	// Даже для чёрного постера поверхность должна отличаться от фона.
	if background == surface {
		surface = scaleColorToMax(surface, 0x3a)
	}

	accent := posterAccent(dominant, surface)

	palette := model.MoviePalette{
		Background: rgbToHex(background),
		Surface:    rgbToHex(surface),
		Accent:     rgbToHex(accent),
		Text:       rgbToHex(text),
	}

	if err := palette.Validate(); err != nil {
		return model.NeutralMoviePalette(), fmt.Errorf(
			"kinopoisk: palette validation: %w",
			err,
		)
	}

	return palette, nil
}

// posterAccent подбирает насыщенный оттенок постера, достаточно контрастный
// на вычисленной поверхности. Для почти серых постеров используется
// нейтральный золотой акцент.
func posterAccent(
	dominant color.RGBA,
	surface color.RGBA,
) color.RGBA {

	hue, saturation, lightness := rgbToHSL(dominant)

	if saturation < 0.12 {
		return color.RGBA{
			R: 0xe6,
			G: 0xb4,
			B: 0x22,
			A: 0xff,
		}
	}

	if saturation < 0.55 {
		saturation = 0.55
	}

	if lightness < 0.58 {
		lightness = 0.58
	}

	if lightness > 0.72 {
		lightness = 0.72
	}

	accent := hslToRGB(hue, saturation, lightness)

	for i := 0; i < 10; i++ {
		if contrastRatioRGB(accent, surface) >=
			posterMinAccentContrast {

			break
		}

		lightness += 0.04

		if lightness > 0.90 {
			lightness = 0.90
		}

		accent = hslToRGB(hue, saturation, lightness)

		if lightness >= 0.90 {
			break
		}
	}

	if contrastRatioRGB(accent, surface) <
		posterMinAccentContrast {

		return color.RGBA{
			R: 0xf4,
			G: 0xf6,
			B: 0xfa,
			A: 0xff,
		}
	}

	return accent
}

// scaleColorToMax масштабирует RGB так, чтобы максимальный канал стал
// target. Для полностью чёрного цвета возвращается нейтральный серый.
func scaleColorToMax(
	c color.RGBA,
	target int,
) color.RGBA {

	maxChannel := int(c.R)

	if int(c.G) > maxChannel {
		maxChannel = int(c.G)
	}

	if int(c.B) > maxChannel {
		maxChannel = int(c.B)
	}

	if maxChannel == 0 {
		value := clampByte(float64(target))

		return color.RGBA{
			R: value,
			G: value,
			B: value,
			A: 0xff,
		}
	}

	scale := float64(target) / float64(maxChannel)

	return color.RGBA{
		R: clampByte(float64(c.R) * scale),
		G: clampByte(float64(c.G) * scale),
		B: clampByte(float64(c.B) * scale),
		A: 0xff,
	}
}

// darkenForContrast последовательно уменьшает яркость, пока текст не станет
// читаемым. Для выбранного диапазона фон проходит проверку сразу.
func darkenForContrast(
	background color.RGBA,
	text color.RGBA,
) color.RGBA {

	for i := 0; i < 16; i++ {
		if contrastRatioRGB(text, background) >=
			posterMinTextContrast {

			break
		}

		background = color.RGBA{
			R: clampByte(float64(background.R) * 0.88),
			G: clampByte(float64(background.G) * 0.88),
			B: clampByte(float64(background.B) * 0.88),
			A: 0xff,
		}
	}

	return background
}

func rgbToHex(c color.RGBA) string {
	return fmt.Sprintf(
		"#%02x%02x%02x",
		c.R,
		c.G,
		c.B,
	)
}

func clampUnit(value float64) float64 {
	if value < 0 {
		return 0
	}

	if value > 1 {
		return 1
	}

	return value
}

func clampByte(value float64) uint8 {
	if value <= 0 {
		return 0
	}

	if value >= 255 {
		return 255
	}

	return uint8(math.Round(value))
}

// -----------------------------------------------------------------------------
// Color math
// -----------------------------------------------------------------------------

func rgbToHSL(c color.RGBA) (hue, saturation, lightness float64) {
	r := float64(c.R) / 255
	g := float64(c.G) / 255
	b := float64(c.B) / 255

	maxChannel := math.Max(r, math.Max(g, b))
	minChannel := math.Min(r, math.Min(g, b))

	lightness = (maxChannel + minChannel) / 2

	if maxChannel == minChannel {
		return 0, 0, lightness
	}

	delta := maxChannel - minChannel

	if lightness > 0.5 {
		saturation = delta / (2 - maxChannel - minChannel)
	} else {
		saturation = delta / (maxChannel + minChannel)
	}

	switch maxChannel {
	case r:
		hue = (g - b) / delta

		if g < b {
			hue += 6
		}

	case g:
		hue = (b-r)/delta + 2

	case b:
		hue = (r-g)/delta + 4
	}

	hue /= 6

	return hue, saturation, lightness
}

func hslToRGB(
	hue, saturation, lightness float64,
) color.RGBA {

	if saturation <= 0 {
		value := clampByte(lightness * 255)

		return color.RGBA{
			R: value,
			G: value,
			B: value,
			A: 0xff,
		}
	}

	var q float64

	if lightness < 0.5 {
		q = lightness * (1 + saturation)
	} else {
		q = lightness + saturation - lightness*saturation
	}

	p := 2*lightness - q

	return color.RGBA{
		R: clampByte(255 * hueToRGB(p, q, hue+1.0/3)),
		G: clampByte(255 * hueToRGB(p, q, hue)),
		B: clampByte(255 * hueToRGB(p, q, hue-1.0/3)),
		A: 0xff,
	}
}

func hueToRGB(p, q, t float64) float64 {
	if t < 0 {
		t += 1
	}

	if t > 1 {
		t -= 1
	}

	switch {
	case t < 1.0/6:
		return p + (q-p)*6*t

	case t < 0.5:
		return q

	case t < 2.0/3:
		return p + (q-p)*(2.0/3-t)*6

	default:
		return p
	}
}

func posterRelativeLuminance(c color.RGBA) float64 {
	r := posterSRGBToLinear(float64(c.R) / 255)
	g := posterSRGBToLinear(float64(c.G) / 255)
	b := posterSRGBToLinear(float64(c.B) / 255)

	return 0.2126*r + 0.7152*g + 0.0722*b
}

func posterSRGBToLinear(value float64) float64 {
	if value <= 0.03928 {
		return value / 12.92
	}

	return math.Pow((value+0.055)/1.055, 2.4)
}

func contrastRatioRGB(a, b color.RGBA) float64 {
	luminanceA := posterRelativeLuminance(a)
	luminanceB := posterRelativeLuminance(b)

	if luminanceA < luminanceB {
		luminanceA, luminanceB = luminanceB, luminanceA
	}

	return (luminanceA + 0.05) / (luminanceB + 0.05)
}
