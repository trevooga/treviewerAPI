package handler

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"cinema-api/internal/middleware"
	"cinema-api/internal/repository"
	"cinema-api/internal/response"
	"cinema-api/internal/service"
)

type SocialHandler struct {
	social *service.SocialService
	logger *slog.Logger
}

func NewSocialHandler(
	social *service.SocialService,
	logger *slog.Logger,
) *SocialHandler {
	return &SocialHandler{
		social: social,
		logger: logger,
	}
}

type markResponse struct {
	ArtID int64 `json:"art_id"`
	Mark  int16 `json:"mark"`
}

type friendResponse struct {
	userResponse
	AvatarURL string `json:"avatar_url"`
}

type commentResponse struct {
	ID         int64     `json:"id"`
	UserID     int64     `json:"user_id"`
	AuthorName string    `json:"author_name"`
	Text       string    `json:"text"`
	ParentID   int64     `json:"parent_id"`
	CreatedAt  time.Time `json:"created_at"`
}

func toMarkResponses(marks []repository.Mark) []markResponse {
	out := make([]markResponse, 0, len(marks))
	for _, m := range marks {
		out = append(out, markResponse{ArtID: m.ArtID, Mark: m.Score})
	}
	return out
}

func toCommentResponses(comments []repository.ThreadComment) []commentResponse {
	out := make([]commentResponse, 0, len(comments))
	for _, cm := range comments {
		out = append(out, commentResponse{
			ID:         cm.ID,
			UserID:     cm.UID,
			AuthorName: cm.AuthorName,
			Text:       cm.Text,
			ParentID:   cm.ParentID,
			CreatedAt:  cm.CreatedAt,
		})
	}
	return out
}

// ---------------------------------------------------------------------------
// Friends
// ---------------------------------------------------------------------------

// ListFriends возвращает тех, кого добавил текущий пользователь.
//
// GET /api/v1/me/friends?page=&limit=
func (h *SocialHandler) ListFriends(c *gin.Context) {
	uid, ok := currentUID(c)
	if !ok {
		return
	}
	limit, offset, ok := paginationParams(c)
	if !ok {
		return
	}

	friends, err := h.social.ListFriends(c.Request.Context(), uid, limit, offset)
	if err != nil {
		handleServiceError(c, h.logger, err)
		return
	}

	out := make([]friendResponse, 0, len(friends))
	for _, friend := range friends {
		out = append(out, friendResponse{
			userResponse: toUserResponse(friend.User),
			AvatarURL:    mediaURL(friend.ID, "avatar", friend.AvatarAt),
		})
	}
	response.JSON(c, http.StatusOK, out, middleware.GetRequestID(c))
}

// AddFriend добавляет пользователя в друзья.
//
// POST /api/v1/me/friends   {"user_id": 5}
func (h *SocialHandler) AddFriend(c *gin.Context) {
	uid, ok := currentUID(c)
	if !ok {
		return
	}

	var req struct {
		UserID int64 `json:"user_id"`
	}
	if !bindJSON(c, &req) {
		return
	}

	if err := h.social.AddFriend(c.Request.Context(), uid, req.UserID); err != nil {
		handleServiceError(c, h.logger, err)
		return
	}

	c.Status(http.StatusCreated)
}

// RemoveFriend убирает пользователя из друзей.
//
// DELETE /api/v1/me/friends/:id
func (h *SocialHandler) RemoveFriend(c *gin.Context) {
	uid, ok := currentUID(c)
	if !ok {
		return
	}
	friendID, ok := pathID(c, "id")
	if !ok {
		return
	}

	if err := h.social.RemoveFriend(c.Request.Context(), uid, friendID); err != nil {
		handleServiceError(c, h.logger, err)
		return
	}

	c.Status(http.StatusNoContent)
}

// ---------------------------------------------------------------------------
// Favorites
// ---------------------------------------------------------------------------

// ListFavorites возвращает id избранных фильмов: [603, 1234, ...].
//
// GET /api/v1/me/favorites?page=&limit=
func (h *SocialHandler) ListFavorites(c *gin.Context) {
	uid, ok := currentUID(c)
	if !ok {
		return
	}
	limit, offset, ok := paginationParams(c)
	if !ok {
		return
	}

	ids, err := h.social.ListFavorites(c.Request.Context(), uid, limit, offset)
	if err != nil {
		handleServiceError(c, h.logger, err)
		return
	}

	response.JSON(c, http.StatusOK, ids, middleware.GetRequestID(c))
}

// AddFavorite добавляет фильм в избранное. Повторный вызов безопасен.
//
// PUT /api/v1/me/favorites/:artid
func (h *SocialHandler) AddFavorite(c *gin.Context) {
	uid, ok := currentUID(c)
	if !ok {
		return
	}
	artID, ok := pathID(c, "artid")
	if !ok {
		return
	}

	if err := h.social.AddFavorite(c.Request.Context(), uid, artID); err != nil {
		handleServiceError(c, h.logger, err)
		return
	}

	c.Status(http.StatusNoContent)
}

// RemoveFavorite убирает фильм из избранного.
//
// DELETE /api/v1/me/favorites/:artid
func (h *SocialHandler) RemoveFavorite(c *gin.Context) {
	uid, ok := currentUID(c)
	if !ok {
		return
	}
	artID, ok := pathID(c, "artid")
	if !ok {
		return
	}

	if err := h.social.RemoveFavorite(c.Request.Context(), uid, artID); err != nil {
		handleServiceError(c, h.logger, err)
		return
	}

	c.Status(http.StatusNoContent)
}

// ---------------------------------------------------------------------------
// Marks
// ---------------------------------------------------------------------------

// ListMarks возвращает оценки текущего пользователя.
//
// GET /api/v1/me/marks?page=&limit=
func (h *SocialHandler) ListMarks(c *gin.Context) {
	uid, ok := currentUID(c)
	if !ok {
		return
	}
	limit, offset, ok := paginationParams(c)
	if !ok {
		return
	}

	marks, err := h.social.ListMarks(c.Request.Context(), uid, limit, offset)
	if err != nil {
		handleServiceError(c, h.logger, err)
		return
	}

	response.JSON(c, http.StatusOK, toMarkResponses(marks), middleware.GetRequestID(c))
}

// SetMark ставит оценку фильму или меняет существующую.
//
// PUT /api/v1/me/marks/:artid   {"mark": 8}
func (h *SocialHandler) SetMark(c *gin.Context) {
	uid, ok := currentUID(c)
	if !ok {
		return
	}
	artID, ok := pathID(c, "artid")
	if !ok {
		return
	}

	var req struct {
		Mark int `json:"mark"`
	}
	if !bindJSON(c, &req) {
		return
	}

	if err := h.social.SetMark(c.Request.Context(), uid, artID, req.Mark); err != nil {
		handleServiceError(c, h.logger, err)
		return
	}

	c.Status(http.StatusNoContent)
}

// RemoveMark удаляет оценку.
//
// DELETE /api/v1/me/marks/:artid
func (h *SocialHandler) RemoveMark(c *gin.Context) {
	uid, ok := currentUID(c)
	if !ok {
		return
	}
	artID, ok := pathID(c, "artid")
	if !ok {
		return
	}

	if err := h.social.RemoveMark(c.Request.Context(), uid, artID); err != nil {
		handleServiceError(c, h.logger, err)
		return
	}

	c.Status(http.StatusNoContent)
}

// ---------------------------------------------------------------------------
// Comments
// ---------------------------------------------------------------------------

// ListComments возвращает комментарии к фильму (публичный).
//
// GET /api/v1/movies/:id/comments?page=&limit=
func (h *SocialHandler) ListComments(c *gin.Context) {
	artID, ok := pathID(c, "id")
	if !ok {
		return
	}
	limit, offset, ok := paginationParams(c)
	if !ok {
		return
	}

	comments, err := h.social.ListComments(c.Request.Context(), artID, limit, offset)
	if err != nil {
		handleServiceError(c, h.logger, err)
		return
	}

	response.JSON(c, http.StatusOK, toCommentResponses(comments), middleware.GetRequestID(c))
}

// AddComment добавляет комментарий к фильму.
//
// POST /api/v1/movies/:id/comments   {"text": "...", "parent_id": 12}
// parent_id необязателен: с ним комментарий становится ответом в ветке.
func (h *SocialHandler) AddComment(c *gin.Context) {
	uid, ok := currentUID(c)
	if !ok {
		return
	}
	artID, ok := pathID(c, "id")
	if !ok {
		return
	}

	var req struct {
		Text     string `json:"text"`
		ParentID int64  `json:"parent_id"`
	}
	if !bindJSON(c, &req) {
		return
	}

	id, err := h.social.AddComment(c.Request.Context(), uid, artID, req.Text, req.ParentID)
	if err != nil {
		handleServiceError(c, h.logger, err)
		return
	}

	response.JSON(c, http.StatusCreated, gin.H{"id": id}, middleware.GetRequestID(c))
}

// EditComment меняет текст своего комментария.
//
// PATCH /api/v1/comments/:id   {"text": "..."}
func (h *SocialHandler) EditComment(c *gin.Context) {
	uid, ok := currentUID(c)
	if !ok {
		return
	}
	id, ok := pathID(c, "id")
	if !ok {
		return
	}

	var req struct {
		Text string `json:"text"`
	}
	if !bindJSON(c, &req) {
		return
	}

	if err := h.social.EditComment(c.Request.Context(), id, uid, req.Text); err != nil {
		handleServiceError(c, h.logger, err)
		return
	}

	c.Status(http.StatusNoContent)
}

// DeleteComment удаляет свой комментарий.
//
// DELETE /api/v1/comments/:id
func (h *SocialHandler) DeleteComment(c *gin.Context) {
	uid, ok := currentUID(c)
	if !ok {
		return
	}
	id, ok := pathID(c, "id")
	if !ok {
		return
	}

	if err := h.social.DeleteComment(c.Request.Context(), id, uid); err != nil {
		handleServiceError(c, h.logger, err)
		return
	}

	c.Status(http.StatusNoContent)
}
