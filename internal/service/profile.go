package service

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"cinema-api/internal/client/kinopoisk"
	"cinema-api/internal/model"
	"cinema-api/internal/repository"
)

const (
	PolicyAll     = "all"
	PolicyFriends = "friends"
	PolicyNobody  = "nobody"

	maxReviewLen   = 2000
	maxTagRunes    = 24
	minSearchRunes = 2
	maxSearchRunes = 50
	searchLimit    = 20

	minKDFIterations = 100_000
	maxKDFIterations = 5_000_000
	maxPublicKeyLen  = 512
	maxWrappedKeyLen = 2048

	// maxConcurrentBannerPalettes ограничивает одновременное декодирование
	// сохранённых обложек. Палитра необязательна, поэтому при занятых слотах
	// запрос не создаёт фоновую очередь: он либо ждёт освобождения слота в
	// рамках своего контекста, либо возвращает профиль без палитры.
	maxConcurrentBannerPalettes = 4
)

// bannerPaletteSlots — процессный ограничитель дорогого декодирования
// обложек. Палитра нигде не кэшируется, поэтому заменённая или удалённая
// обложка не может получить устаревшие цвета.
var bannerPaletteSlots = make(chan struct{}, maxConcurrentBannerPalettes)

var tagColorRe = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

// ProfileView — профиль глазами конкретного зрителя (viewer = 0 для гостя).
type ProfileView struct {
	repository.Profile
	CanMessage bool
	IsFriend   bool
	HasKeys    bool
	// BannerPalette — необязательная палитра, вычисленная сервером из
	// сохранённых байтов той обложки, которую профиль уже вернул в BannerAt.
	// При отсутствии, ошибке чтения или декодирования поле остаётся nil, а
	// остальные поля профиля возвращаются без изменений.
	BannerPalette *model.MoviePalette `json:"banner_palette,omitempty"`
}

// ProfileService — профиль, настройки, картинки, ключи шифрования, отзывы и теги.
type ProfileService struct {
	repo     *repository.Repo
	users    *UserService
	antispam *Antispam
}

func NewProfileService(repo *repository.Repo, users *UserService, antispam *Antispam) *ProfileService {
	return &ProfileService{repo: repo, users: users, antispam: antispam}
}

// ---------- Профиль и настройки ----------

func (s *ProfileService) View(ctx context.Context, viewer, id int64) (ProfileView, error) {
	if err := validateIDs(id); err != nil {
		return ProfileView{}, err
	}
	p, err := s.repo.GetProfile(ctx, id)
	if err != nil {
		return ProfileView{}, err
	}

	view := ProfileView{Profile: p}
	if _, err := s.repo.GetPublicKey(ctx, id); err == nil {
		view.HasKeys = true
	} else if !errors.Is(err, repository.ErrNotFound) {
		return ProfileView{}, err
	}

	if viewer > 0 && viewer != id {
		if view.IsFriend, err = s.repo.IsFriend(ctx, viewer, id); err != nil {
			return ProfileView{}, err
		}
		if view.CanMessage, err = s.canMessage(ctx, viewer, p); err != nil {
			return ProfileView{}, err
		}
	}

	s.enrichBannerPalette(ctx, id, &view)
	return view, nil
}

// enrichBannerPalette добавляет необязательную палитру, вычисленную из уже
// сохранённой обложки. Источником служат только байты, которые repository
// читает по точной идентичности обложки (uid + banner_at), поэтому палитра
// не может относиться к другой или более новой картинке. Любая ошибка чтения,
// превышение лимита, отмена контекста или непригодное изображение просто
// оставляют палитру nil и не ломают ответ с профилем.
func (s *ProfileService) enrichBannerPalette(ctx context.Context, id int64, view *ProfileView) {
	if view == nil {
		return
	}
	// Палитра действительна только вместе с той обложкой, которую профиль
	// сейчас отдаёт. Сбрасываем возможное прошлое значение и не пытаемся
	// читать медиа, если баннера нет или view относится к другому профилю.
	view.BannerPalette = nil
	if view.BannerAt == nil || view.BannerAt.IsZero() || view.ID != id {
		return
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if ctx.Err() != nil {
		return
	}

	// Ожидание ограничено контекстом запроса; фоновой очереди и общего
	// кэша нет, поэтому число одновременно декодируемых обложек ограничено
	// размером канала.
	select {
	case bannerPaletteSlots <- struct{}{}:
		defer func() { <-bannerPaletteSlots }()
	case <-ctx.Done():
		return
	}

	data, err := s.repo.GetBannerForPalette(ctx, id, *view.BannerAt)
	if err != nil {
		return
	}

	palette, err := kinopoisk.PosterPaletteFromBytes(data)
	if err != nil {
		return
	}
	if err := palette.Validate(); err != nil {
		return
	}
	if ctx.Err() != nil {
		return
	}

	view.BannerPalette = &palette
}

// canMessage: «друзья» — это люди, которых получатель сам добавил в друзья.
func (s *ProfileService) canMessage(ctx context.Context, sender int64, recipient repository.Profile) (bool, error) {
	switch recipient.MessagePolicy {
	case PolicyAll:
		return true, nil
	case PolicyFriends:
		return s.repo.IsFriend(ctx, recipient.ID, sender)
	default:
		return false, nil
	}
}

// UpdateSettings меняет политику сообщений и любимый фильм (0 — убрать).
func (s *ProfileService) UpdateSettings(ctx context.Context, uid int64, policy string, favorite int64) error {
	if err := validateIDs(uid); err != nil {
		return err
	}
	if policy != PolicyAll && policy != PolicyFriends && policy != PolicyNobody {
		return invalid("message_policy must be all, friends or nobody")
	}
	if favorite < 0 {
		return invalid("favorite_movie_id must not be negative")
	}
	if err := s.antispam.Check(ctx, ActionProfileWrite, uid); err != nil {
		return err
	}

	var fav *int64
	if favorite > 0 {
		fav = &favorite
	}
	return s.repo.UpdateSettings(ctx, uid, policy, fav)
}

// Search ищет людей по отображаемому имени или точному логину.
func (s *ProfileService) Search(ctx context.Context, uid int64, query string) ([]repository.UserBrief, error) {
	query = strings.TrimSpace(query)
	n := utf8.RuneCountInString(query)
	if n < minSearchRunes || n > maxSearchRunes {
		return nil, invalid(fmt.Sprintf("query must be %d-%d characters", minSearchRunes, maxSearchRunes))
	}
	if err := s.antispam.Check(ctx, ActionSearchUsers, uid); err != nil {
		return nil, err
	}

	lower := strings.ToLower(query)
	pattern := "%" + escapeLike(lower) + "%"
	return s.repo.SearchUsers(ctx, pattern, s.users.hashUsername(normalizeUsername(query)), lower, searchLimit)
}

func escapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

// ---------- Картинки ----------

func (s *ProfileService) PutMedia(ctx context.Context, uid int64, kind MediaKind, data []byte) error {
	if err := validateIDs(uid); err != nil {
		return err
	}
	if err := s.antispam.Check(ctx, ActionUpload, uid); err != nil {
		return err
	}
	processed, err := ProcessImage(data, kind)
	if err != nil {
		return err
	}
	return s.repo.PutMedia(ctx, uid, string(kind), processed)
}

func (s *ProfileService) GetMedia(ctx context.Context, uid int64, kind MediaKind) ([]byte, time.Time, error) {
	if err := validateIDs(uid); err != nil {
		return nil, time.Time{}, err
	}
	return s.repo.GetMedia(ctx, uid, string(kind))
}

func (s *ProfileService) DeleteMedia(ctx context.Context, uid int64, kind MediaKind) error {
	if err := validateIDs(uid); err != nil {
		return err
	}
	return s.repo.DeleteMedia(ctx, uid, string(kind))
}

// ---------- Ключи шифрования ----------

// PutKeys сохраняет публичный ключ и закрытый ключ, зашифрованный на клиенте.
// Сервер проверяет только формат: расшифровать закрытый ключ он не может.
func (s *ProfileService) PutKeys(ctx context.Context, uid int64, k repository.KeyBundle) error {
	if err := validateIDs(uid); err != nil {
		return err
	}
	if err := validateKeyBundle(k); err != nil {
		return err
	}
	if err := s.antispam.Check(ctx, ActionKeys, uid); err != nil {
		return err
	}
	return s.repo.PutKeys(ctx, uid, k)
}

func (s *ProfileService) GetKeys(ctx context.Context, uid int64) (repository.KeyBundle, error) {
	if err := validateIDs(uid); err != nil {
		return repository.KeyBundle{}, err
	}
	return s.repo.GetKeys(ctx, uid)
}

func (s *ProfileService) GetPublicKey(ctx context.Context, uid int64) (string, error) {
	if err := validateIDs(uid); err != nil {
		return "", err
	}
	return s.repo.GetPublicKey(ctx, uid)
}

func validateKeyBundle(k repository.KeyBundle) error {
	fields := []struct {
		name   string
		value  string
		maxLen int
	}{
		{"public_key", k.PublicKey, maxPublicKeyLen},
		{"wrapped_key", k.WrappedKey, maxWrappedKeyLen},
		{"salt", k.Salt, 64},
		{"iv", k.IV, 32},
	}
	for _, f := range fields {
		if f.value == "" || len(f.value) > f.maxLen || !isBase64(f.value) {
			return invalid(f.name + " must be non-empty base64")
		}
	}
	if k.Iterations < minKDFIterations || k.Iterations > maxKDFIterations {
		return invalid(fmt.Sprintf("iterations must be %d-%d", minKDFIterations, maxKDFIterations))
	}
	return nil
}

func isBase64(s string) bool {
	_, err := base64.StdEncoding.DecodeString(s)
	return err == nil
}

// ---------- Отзывы ----------

func (s *ProfileService) PutReview(ctx context.Context, uid int64, rv repository.Review) error {
	if err := validateIDs(uid, rv.ArtID); err != nil {
		return err
	}
	scores := []int16{rv.Atmosphere, rv.Sound, rv.Acting, rv.Graphics, rv.Sets, rv.Plot, rv.Complexity}
	for _, v := range scores {
		if v < minMark || v > maxMark {
			return invalid(fmt.Sprintf("every score must be between %d and %d", minMark, maxMark))
		}
	}

	rv.Text = strings.TrimSpace(rv.Text)
	if utf8.RuneCountInString(rv.Text) > maxReviewLen {
		return invalid(fmt.Sprintf("review must be at most %d characters", maxReviewLen))
	}
	if err := s.antispam.Check(ctx, ActionProfileWrite, uid); err != nil {
		return err
	}
	return s.repo.PutReview(ctx, uid, rv)
}

func (s *ProfileService) DeleteReview(ctx context.Context, uid, artid int64) error {
	if err := validateIDs(uid, artid); err != nil {
		return err
	}
	return s.repo.DeleteReview(ctx, uid, artid)
}

func (s *ProfileService) ListReviews(ctx context.Context, uid int64, limit, offset int) ([]repository.Review, error) {
	if err := validateIDs(uid); err != nil {
		return nil, err
	}
	limit, offset = normalizePage(limit, offset)
	return s.repo.ListReviews(ctx, uid, limit, offset)
}

func (s *ProfileService) GetReview(ctx context.Context, uid, artid int64) (repository.Review, error) {
	if err := validateIDs(uid, artid); err != nil {
		return repository.Review{}, err
	}
	return s.repo.GetReview(ctx, uid, artid)
}

// ---------- Теги ----------

func (s *ProfileService) PutTag(ctx context.Context, uid int64, t repository.Tag) error {
	if err := validateIDs(uid, t.ArtID); err != nil {
		return err
	}
	t.Text = strings.Join(strings.Fields(t.Text), " ")
	if n := utf8.RuneCountInString(t.Text); n < 1 || n > maxTagRunes {
		return invalid(fmt.Sprintf("tag must be 1-%d characters", maxTagRunes))
	}
	if !tagColorRe.MatchString(t.Color) {
		return invalid("color must be #RRGGBB")
	}
	t.Color = strings.ToLower(t.Color)
	if err := s.antispam.Check(ctx, ActionProfileWrite, uid); err != nil {
		return err
	}
	return s.repo.PutTag(ctx, uid, t)
}

func (s *ProfileService) DeleteTag(ctx context.Context, uid, artid int64) error {
	if err := validateIDs(uid, artid); err != nil {
		return err
	}
	return s.repo.DeleteTag(ctx, uid, artid)
}

func (s *ProfileService) ListTags(ctx context.Context, uid int64, limit, offset int) ([]repository.Tag, error) {
	if err := validateIDs(uid); err != nil {
		return nil, err
	}
	limit, offset = normalizePage(limit, offset)
	return s.repo.ListTags(ctx, uid, limit, offset)
}

// Briefs — короткие карточки пользователей по списку id.
func (s *ProfileService) Briefs(ctx context.Context, ids []int64) ([]repository.UserBrief, error) {
	if len(ids) == 0 {
		return []repository.UserBrief{}, nil
	}
	return s.repo.GetUserBriefs(ctx, ids)
}
