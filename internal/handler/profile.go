package handler

import (
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	"cinema-api/internal/middleware"
	"cinema-api/internal/model"
	"cinema-api/internal/repository"
	"cinema-api/internal/response"
	"cinema-api/internal/service"
)

type ProfileHandler struct {
	profiles *service.ProfileService
	logger   *slog.Logger
}

func NewProfileHandler(profiles *service.ProfileService, logger *slog.Logger) *ProfileHandler {
	return &ProfileHandler{profiles: profiles, logger: logger}
}

type profileResponse struct {
	ID          int64  `json:"id"`
	DisplayName string `json:"display_name"`
	AvatarURL   string `json:"avatar_url"`
	BannerURL   string `json:"banner_url"`
	// BannerPalette — необязательная палитра сохранённой обложки. Поле
	// опускается, когда обложка не отдаётся или палитру не удалось получить,
	// поэтому старые клиенты продолжают получать прежний JSON.
	BannerPalette   *model.MoviePalette `json:"banner_palette,omitempty"`
	FavoriteMovieID int64               `json:"favorite_movie_id"`
	CanMessage      bool                `json:"can_message"`
	IsFriend        bool                `json:"is_friend"`
	HasKeys         bool                `json:"has_keys"`
	// MessagePolicy отдаётся только владельцу профиля.
	MessagePolicy string `json:"message_policy,omitempty"`
}

type userBriefResponse struct {
	ID          int64  `json:"id"`
	DisplayName string `json:"display_name"`
	AvatarURL   string `json:"avatar_url"`
}

type reviewBody struct {
	Atmosphere int16  `json:"atmosphere"`
	Sound      int16  `json:"sound"`
	Acting     int16  `json:"acting"`
	Graphics   int16  `json:"graphics"`
	Sets       int16  `json:"sets"`
	Plot       int16  `json:"plot"`
	Complexity int16  `json:"complexity"`
	Recommend  bool   `json:"recommend"`
	Text       string `json:"text"`
}

type reviewResponse struct {
	ArtID int64 `json:"art_id"`
	reviewBody
	Overall   float64   `json:"overall"`
	UpdatedAt time.Time `json:"updated_at"`
}

type tagBody struct {
	Text      string `json:"text"`
	Color     string `json:"color"`
	Bold      bool   `json:"bold"`
	Glow      bool   `json:"glow"`
	Pixel     bool   `json:"pixel"`
	Underline bool   `json:"underline"`
}

type tagResponse struct {
	ArtID int64 `json:"art_id"`
	tagBody
}

type keysBody struct {
	PublicKey  string `json:"public_key"`
	WrappedKey string `json:"wrapped_key"`
	Salt       string `json:"salt"`
	IV         string `json:"iv"`
	Iterations int    `json:"iterations"`
}

// mediaURL — адрес картинки с версией, чтобы браузер сбрасывал кэш после замены.
func mediaURL(uid int64, kind string, updated *time.Time) string {
	if updated == nil {
		return ""
	}
	return fmt.Sprintf("/api/v1/users/%d/%s?v=%d", uid, kind, updated.Unix())
}

func toProfileResponse(v service.ProfileView, own bool) profileResponse {
	out := profileResponse{
		ID:          v.ID,
		DisplayName: v.DisplayName,
		AvatarURL:   mediaURL(v.ID, "avatar", v.AvatarAt),
		BannerURL:   mediaURL(v.ID, "banner", v.BannerAt),
		CanMessage:  v.CanMessage,
		IsFriend:    v.IsFriend,
		HasKeys:     v.HasKeys,
	}
	if v.FavoriteMovie != nil {
		out.FavoriteMovieID = *v.FavoriteMovie
	}
	if own {
		out.MessagePolicy = v.MessagePolicy
	}
	// Палитра имеет смысл только вместе с отданной обложкой. Сервис уже
	// проверил цвета, здесь дополнительно копируем значение, чтобы ответ не
	// зависел от указателя во внутренней модели, и страхуемся от
	// непровалидированных цветов.
	if out.BannerURL != "" && v.BannerPalette != nil && v.BannerPalette.Validate() == nil {
		palette := *v.BannerPalette
		out.BannerPalette = &palette
	}
	return out
}

func toUserBriefs(users []repository.UserBrief) []userBriefResponse {
	out := make([]userBriefResponse, 0, len(users))
	for _, u := range users {
		out = append(out, userBriefResponse{
			ID:          u.ID,
			DisplayName: u.DisplayName,
			AvatarURL:   mediaURL(u.ID, "avatar", u.AvatarAt),
		})
	}
	return out
}

func toReviewResponse(r repository.Review) reviewResponse {
	return reviewResponse{
		ArtID: r.ArtID,
		reviewBody: reviewBody{
			Atmosphere: r.Atmosphere, Sound: r.Sound, Acting: r.Acting, Graphics: r.Graphics,
			Sets: r.Sets, Plot: r.Plot, Complexity: r.Complexity, Recommend: r.Recommend, Text: r.Text,
		},
		Overall:   r.Overall,
		UpdatedAt: r.UpdatedAt,
	}
}

func toReviewResponses(reviews []repository.Review) []reviewResponse {
	out := make([]reviewResponse, 0, len(reviews))
	for _, r := range reviews {
		out = append(out, toReviewResponse(r))
	}
	return out
}

func toTagResponses(tags []repository.Tag) []tagResponse {
	out := make([]tagResponse, 0, len(tags))
	for _, t := range tags {
		out = append(out, tagResponse{
			ArtID:   t.ArtID,
			tagBody: tagBody{Text: t.Text, Color: t.Color, Bold: t.Bold, Glow: t.Glow, Pixel: t.Pixel, Underline: t.Underline},
		})
	}
	return out
}

// ---------------------------------------------------------------------------
// Профили
// ---------------------------------------------------------------------------

// GetUser — публичный профиль. Для вошедшего пользователя добавляет can_message и is_friend.
//
// GET /api/v1/users/:id
func (h *ProfileHandler) GetUser(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	viewer, _ := middleware.GetUserID(c)

	view, err := h.profiles.View(c.Request.Context(), viewer, id)
	if err != nil {
		handleServiceError(c, h.logger, err)
		return
	}
	response.JSON(c, http.StatusOK, toProfileResponse(view, viewer == id), middleware.GetRequestID(c))
}

// GetMe — профиль текущего пользователя вместе с настройками.
//
// GET /api/v1/me
func (h *ProfileHandler) GetMe(c *gin.Context) {
	uid, ok := currentUID(c)
	if !ok {
		return
	}
	view, err := h.profiles.View(c.Request.Context(), uid, uid)
	if err != nil {
		handleServiceError(c, h.logger, err)
		return
	}
	response.JSON(c, http.StatusOK, toProfileResponse(view, true), middleware.GetRequestID(c))
}

// SearchUsers ищет людей по имени или точному логину.
//
// GET /api/v1/users/search?q=нео
func (h *ProfileHandler) SearchUsers(c *gin.Context) {
	uid, ok := currentUID(c)
	if !ok {
		return
	}
	users, err := h.profiles.Search(c.Request.Context(), uid, c.Query("q"))
	if err != nil {
		handleServiceError(c, h.logger, err)
		return
	}
	response.JSON(c, http.StatusOK, toUserBriefs(users), middleware.GetRequestID(c))
}

// UpdateSettings меняет политику личных сообщений и любимый фильм.
//
// PATCH /api/v1/me/settings   {"message_policy": "friends", "favorite_movie_id": 258687}
func (h *ProfileHandler) UpdateSettings(c *gin.Context) {
	uid, ok := currentUID(c)
	if !ok {
		return
	}
	var req struct {
		MessagePolicy   string `json:"message_policy"`
		FavoriteMovieID int64  `json:"favorite_movie_id"`
	}
	if !bindJSON(c, &req) {
		return
	}
	if err := h.profiles.UpdateSettings(c.Request.Context(), uid, req.MessagePolicy, req.FavoriteMovieID); err != nil {
		handleServiceError(c, h.logger, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// ---------------------------------------------------------------------------
// Аватар и обложка
// ---------------------------------------------------------------------------

func mediaKindParam(c *gin.Context) (service.MediaKind, bool) {
	kind, err := service.ParseMediaKind(c.Param("kind"))
	if err != nil {
		response.ErrorResponseJSON(c, http.StatusBadRequest, "INVALID_INPUT", "kind must be avatar or banner", middleware.GetRequestID(c))
		return "", false
	}
	return kind, true
}

// PutMedia принимает картинку телом запроса (image/jpeg или image/png).
// Сервер уменьшает её: аватар до 256×256, обложку до 1500×500.
//
// PUT /api/v1/me/media/:kind
func (h *ProfileHandler) PutMedia(c *gin.Context) {
	uid, ok := currentUID(c)
	if !ok {
		return
	}
	kind, ok := mediaKindParam(c)
	if !ok {
		return
	}

	data, err := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, service.MaxUploadBytes))
	if err != nil {
		response.ErrorResponseJSON(c, http.StatusRequestEntityTooLarge, "REQUEST_TOO_LARGE",
			"Image must be at most 5 MiB", middleware.GetRequestID(c))
		return
	}

	if err := h.profiles.PutMedia(c.Request.Context(), uid, kind, data); err != nil {
		handleServiceError(c, h.logger, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// DeleteMedia убирает аватар или обложку.
//
// DELETE /api/v1/me/media/:kind
func (h *ProfileHandler) DeleteMedia(c *gin.Context) {
	uid, ok := currentUID(c)
	if !ok {
		return
	}
	kind, ok := mediaKindParam(c)
	if !ok {
		return
	}
	if err := h.profiles.DeleteMedia(c.Request.Context(), uid, kind); err != nil {
		handleServiceError(c, h.logger, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// GetMedia отдаёт аватар или обложку пользователя как JPEG.
//
// GET /api/v1/users/:id/avatar, GET /api/v1/users/:id/banner
func (h *ProfileHandler) GetMedia(kind service.MediaKind) gin.HandlerFunc {
	return func(c *gin.Context) {
		id, ok := pathID(c, "id")
		if !ok {
			return
		}
		data, updated, err := h.profiles.GetMedia(c.Request.Context(), id, kind)
		if err != nil {
			handleServiceError(c, h.logger, err)
			return
		}

		etag := `"` + strconv.FormatInt(updated.UnixNano(), 36) + `"`
		c.Header("ETag", etag)
		c.Header("Cache-Control", "public, max-age=86400")
		c.Header("Content-Security-Policy", "default-src 'none'")
		if c.GetHeader("If-None-Match") == etag {
			c.Status(http.StatusNotModified)
			return
		}
		c.Data(http.StatusOK, "image/jpeg", data)
	}
}

// ---------------------------------------------------------------------------
// Ключи шифрования
// ---------------------------------------------------------------------------

// GetKeys отдаёт владельцу его зашифрованный закрытый ключ, чтобы открыть его на новом устройстве.
//
// GET /api/v1/me/keys
func (h *ProfileHandler) GetKeys(c *gin.Context) {
	uid, ok := currentUID(c)
	if !ok {
		return
	}
	k, err := h.profiles.GetKeys(c.Request.Context(), uid)
	if err != nil {
		handleServiceError(c, h.logger, err)
		return
	}
	response.JSON(c, http.StatusOK, keysBody(k), middleware.GetRequestID(c))
}

// PutKeys сохраняет публичный ключ и закрытый ключ, зашифрованный ключом из пароля.
//
// PUT /api/v1/me/keys
func (h *ProfileHandler) PutKeys(c *gin.Context) {
	uid, ok := currentUID(c)
	if !ok {
		return
	}
	var req keysBody
	if !bindJSON(c, &req) {
		return
	}
	if err := h.profiles.PutKeys(c.Request.Context(), uid, repository.KeyBundle(req)); err != nil {
		handleServiceError(c, h.logger, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// GetPublicKey — публичный ключ собеседника для шифрования сообщений.
//
// GET /api/v1/users/:id/public-key
func (h *ProfileHandler) GetPublicKey(c *gin.Context) {
	if _, ok := currentUID(c); !ok {
		return
	}
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	key, err := h.profiles.GetPublicKey(c.Request.Context(), id)
	if err != nil {
		handleServiceError(c, h.logger, err)
		return
	}
	response.JSON(c, http.StatusOK, gin.H{"user_id": id, "public_key": key}, middleware.GetRequestID(c))
}

// ---------------------------------------------------------------------------
// Отзывы и теги
// ---------------------------------------------------------------------------

// ListUserReviews — отзывы пользователя (публично).
//
// GET /api/v1/users/:id/reviews?page=&limit=
func (h *ProfileHandler) ListUserReviews(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	h.listReviews(c, id)
}

// ListMyReviews — свои отзывы.
//
// GET /api/v1/me/reviews?page=&limit=
func (h *ProfileHandler) ListMyReviews(c *gin.Context) {
	uid, ok := currentUID(c)
	if !ok {
		return
	}
	h.listReviews(c, uid)
}

func (h *ProfileHandler) listReviews(c *gin.Context, uid int64) {
	limit, offset, ok := paginationParams(c)
	if !ok {
		return
	}
	reviews, err := h.profiles.ListReviews(c.Request.Context(), uid, limit, offset)
	if err != nil {
		handleServiceError(c, h.logger, err)
		return
	}
	response.JSON(c, http.StatusOK, toReviewResponses(reviews), middleware.GetRequestID(c))
}

// GetMyReview — свой отзыв на фильм.
//
// GET /api/v1/me/reviews/:artid
func (h *ProfileHandler) GetMyReview(c *gin.Context) {
	uid, ok := currentUID(c)
	if !ok {
		return
	}
	artID, ok := pathID(c, "artid")
	if !ok {
		return
	}
	rv, err := h.profiles.GetReview(c.Request.Context(), uid, artID)
	if err != nil {
		handleServiceError(c, h.logger, err)
		return
	}
	response.JSON(c, http.StatusOK, toReviewResponse(rv), middleware.GetRequestID(c))
}

// PutReview ставит или меняет расширенную оценку фильма.
//
// PUT /api/v1/me/reviews/:artid
func (h *ProfileHandler) PutReview(c *gin.Context) {
	uid, ok := currentUID(c)
	if !ok {
		return
	}
	artID, ok := pathID(c, "artid")
	if !ok {
		return
	}
	var req reviewBody
	if !bindJSON(c, &req) {
		return
	}
	rv := repository.Review{
		ArtID: artID, Atmosphere: req.Atmosphere, Sound: req.Sound, Acting: req.Acting,
		Graphics: req.Graphics, Sets: req.Sets, Plot: req.Plot, Complexity: req.Complexity,
		Recommend: req.Recommend, Text: req.Text,
	}
	if err := h.profiles.PutReview(c.Request.Context(), uid, rv); err != nil {
		handleServiceError(c, h.logger, err)
		return
	}
	h.GetMyReview(c)
}

// DeleteReview удаляет свою оценку фильма.
//
// DELETE /api/v1/me/reviews/:artid
func (h *ProfileHandler) DeleteReview(c *gin.Context) {
	uid, ok := currentUID(c)
	if !ok {
		return
	}
	artID, ok := pathID(c, "artid")
	if !ok {
		return
	}
	if err := h.profiles.DeleteReview(c.Request.Context(), uid, artID); err != nil {
		handleServiceError(c, h.logger, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// ListUserTags — теги к фильмам в профиле пользователя (публично).
//
// GET /api/v1/users/:id/tags?page=&limit=
func (h *ProfileHandler) ListUserTags(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	limit, offset, ok := paginationParams(c)
	if !ok {
		return
	}
	tags, err := h.profiles.ListTags(c.Request.Context(), id, limit, offset)
	if err != nil {
		handleServiceError(c, h.logger, err)
		return
	}
	response.JSON(c, http.StatusOK, toTagResponses(tags), middleware.GetRequestID(c))
}

// PutTag ставит тег фильму: до 24 символов, цвет #RRGGBB и стили.
//
// PUT /api/v1/me/tags/:artid
func (h *ProfileHandler) PutTag(c *gin.Context) {
	uid, ok := currentUID(c)
	if !ok {
		return
	}
	artID, ok := pathID(c, "artid")
	if !ok {
		return
	}
	var req tagBody
	if !bindJSON(c, &req) {
		return
	}
	t := repository.Tag{
		ArtID: artID, Text: req.Text, Color: req.Color,
		Bold: req.Bold, Glow: req.Glow, Pixel: req.Pixel, Underline: req.Underline,
	}
	if err := h.profiles.PutTag(c.Request.Context(), uid, t); err != nil {
		handleServiceError(c, h.logger, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// DeleteTag убирает тег фильма.
//
// DELETE /api/v1/me/tags/:artid
func (h *ProfileHandler) DeleteTag(c *gin.Context) {
	uid, ok := currentUID(c)
	if !ok {
		return
	}
	artID, ok := pathID(c, "artid")
	if !ok {
		return
	}
	if err := h.profiles.DeleteTag(c.Request.Context(), uid, artID); err != nil {
		handleServiceError(c, h.logger, err)
		return
	}
	c.Status(http.StatusNoContent)
}
