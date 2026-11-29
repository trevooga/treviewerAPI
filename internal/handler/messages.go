package handler

import (
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	"cinema-api/internal/middleware"
	"cinema-api/internal/repository"
	"cinema-api/internal/response"
	"cinema-api/internal/service"
)

type MessageHandler struct {
	messages *service.MessageService
	profiles *service.ProfileService
	logger   *slog.Logger
}

func NewMessageHandler(messages *service.MessageService, profiles *service.ProfileService, logger *slog.Logger) *MessageHandler {
	return &MessageHandler{messages: messages, profiles: profiles, logger: logger}
}

type messageResponse struct {
	ID         int64      `json:"id"`
	SenderID   int64      `json:"sender_id"`
	Recipient  int64      `json:"recipient_id"`
	Ciphertext string     `json:"ciphertext"`
	IV         string     `json:"iv"`
	CreatedAt  time.Time  `json:"created_at"`
	EditedAt   *time.Time `json:"edited_at"`
	ReadAt     *time.Time `json:"read_at"`
	Deleted    bool       `json:"deleted"`
	UpdatedAt  time.Time  `json:"updated_at"`
}

type conversationResponse struct {
	Peer        userBriefResponse `json:"peer"`
	Unread      int               `json:"unread"`
	LastMessage messageResponse   `json:"last_message"`
}

type cipherBody struct {
	Ciphertext string `json:"ciphertext"`
	IV         string `json:"iv"`
}

func toMessageResponse(m repository.Message) messageResponse {
	return messageResponse{
		ID: m.ID, SenderID: m.Sender, Recipient: m.Recipient,
		Ciphertext: m.Ciphertext, IV: m.IV,
		CreatedAt: m.CreatedAt, EditedAt: m.EditedAt, ReadAt: m.ReadAt,
		Deleted: m.Deleted, UpdatedAt: m.UpdatedAt,
	}
}

func toMessageResponses(msgs []repository.Message) []messageResponse {
	out := make([]messageResponse, 0, len(msgs))
	for _, m := range msgs {
		out = append(out, toMessageResponse(m))
	}
	return out
}

// Conversations — список диалогов с последним (зашифрованным) сообщением.
//
// GET /api/v1/me/conversations
func (h *MessageHandler) Conversations(c *gin.Context) {
	uid, ok := currentUID(c)
	if !ok {
		return
	}
	ctx := c.Request.Context()

	convs, err := h.messages.Conversations(ctx, uid)
	if err != nil {
		handleServiceError(c, h.logger, err)
		return
	}

	ids := make([]int64, 0, len(convs))
	for _, cv := range convs {
		ids = append(ids, cv.Peer)
	}
	peers, err := h.profiles.Briefs(ctx, ids)
	if err != nil {
		handleServiceError(c, h.logger, err)
		return
	}
	byID := map[int64]userBriefResponse{}
	for _, p := range toUserBriefs(peers) {
		byID[p.ID] = p
	}

	out := make([]conversationResponse, 0, len(convs))
	for _, cv := range convs {
		peer, found := byID[cv.Peer]
		if !found {
			continue
		}
		out = append(out, conversationResponse{
			Peer:        peer,
			Unread:      cv.Unread,
			LastMessage: toMessageResponse(cv.LastMessage),
		})
	}
	response.JSON(c, http.StatusOK, out, middleware.GetRequestID(c))
}

// ListMessages — страница диалога от новых к старым.
//
// GET /api/v1/me/conversations/:id/messages?before=<id сообщения>
func (h *MessageHandler) ListMessages(c *gin.Context) {
	uid, ok := currentUID(c)
	if !ok {
		return
	}
	peer, ok := pathID(c, "id")
	if !ok {
		return
	}
	before, err := strconv.ParseInt(c.DefaultQuery("before", "0"), 10, 64)
	if err != nil || before < 0 {
		response.ErrorResponseJSON(c, http.StatusBadRequest, "INVALID_INPUT", "before must be a message id", middleware.GetRequestID(c))
		return
	}

	msgs, err := h.messages.List(c.Request.Context(), uid, peer, before)
	if err != nil {
		handleServiceError(c, h.logger, err)
		return
	}
	response.JSON(c, http.StatusOK, toMessageResponses(msgs), middleware.GetRequestID(c))
}

// Send отправляет зашифрованное сообщение.
//
// POST /api/v1/me/conversations/:id/messages   {"ciphertext": "...", "iv": "..."}
func (h *MessageHandler) Send(c *gin.Context) {
	uid, ok := currentUID(c)
	if !ok {
		return
	}
	peer, ok := pathID(c, "id")
	if !ok {
		return
	}
	var req cipherBody
	if !bindJSON(c, &req) {
		return
	}

	msg, err := h.messages.Send(c.Request.Context(), uid, peer, req.Ciphertext, req.IV)
	if err != nil {
		handleServiceError(c, h.logger, err)
		return
	}
	response.JSON(c, http.StatusCreated, toMessageResponse(msg), middleware.GetRequestID(c))
}

// MarkRead отмечает входящие сообщения диалога прочитанными.
//
// POST /api/v1/me/conversations/:id/read
func (h *MessageHandler) MarkRead(c *gin.Context) {
	uid, ok := currentUID(c)
	if !ok {
		return
	}
	peer, ok := pathID(c, "id")
	if !ok {
		return
	}
	if err := h.messages.MarkRead(c.Request.Context(), uid, peer); err != nil {
		handleServiceError(c, h.logger, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// Edit заменяет текст своего сообщения (новый шифротекст).
//
// PATCH /api/v1/me/messages/:id   {"ciphertext": "...", "iv": "..."}
func (h *MessageHandler) Edit(c *gin.Context) {
	uid, ok := currentUID(c)
	if !ok {
		return
	}
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	var req cipherBody
	if !bindJSON(c, &req) {
		return
	}

	msg, err := h.messages.Edit(c.Request.Context(), uid, id, req.Ciphertext, req.IV)
	if err != nil {
		handleServiceError(c, h.logger, err)
		return
	}
	response.JSON(c, http.StatusOK, toMessageResponse(msg), middleware.GetRequestID(c))
}

// Delete удаляет своё сообщение у обоих собеседников.
//
// DELETE /api/v1/me/messages/:id
func (h *MessageHandler) Delete(c *gin.Context) {
	uid, ok := currentUID(c)
	if !ok {
		return
	}
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	if err := h.messages.Delete(c.Request.Context(), uid, id); err != nil {
		handleServiceError(c, h.logger, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// Updates returns changes in (updated_at, id) order for reconciliation.
//
// GET /api/v1/me/messages/updates?since=2026-10-26T12:00:00.123456Z&after_id=42
func (h *MessageHandler) Updates(c *gin.Context) {
	uid, ok := currentUID(c)
	if !ok {
		return
	}

	since := time.Unix(0, 0)
	rawSince := c.Query("since")
	if rawSince != "" {
		parsed, err := time.Parse(time.RFC3339Nano, rawSince)
		if err != nil {
			response.ErrorResponseJSON(c, http.StatusBadRequest, "INVALID_INPUT", "since must be RFC 3339 time", middleware.GetRequestID(c))
			return
		}
		since = parsed
	}

	var afterID int64
	if raw, present := c.GetQuery("after_id"); present {
		id, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || id <= 0 || rawSince == "" {
			response.ErrorResponseJSON(c, http.StatusBadRequest, "INVALID_INPUT", "after_id requires since and a positive message id", middleware.GetRequestID(c))
			return
		}
		afterID = id
	}

	msgs, err := h.messages.Updates(c.Request.Context(), uid, since, afterID)
	if err != nil {
		handleServiceError(c, h.logger, err)
		return
	}
	response.JSON(c, http.StatusOK, toMessageResponses(msgs), middleware.GetRequestID(c))
}
