package handler

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"

	"cinema-api/internal/auth"
	"cinema-api/internal/middleware"
	"cinema-api/internal/repository"
	"cinema-api/internal/response"
	"cinema-api/internal/service"
)

type UserHandler struct {
	users        *service.UserService
	tokens       *auth.TokenManager
	logger       *slog.Logger
	cookieSecure bool
}

func NewUserHandler(
	users *service.UserService,
	tokens *auth.TokenManager,
	logger *slog.Logger,
	cookieSecure bool,
) *UserHandler {
	return &UserHandler{
		users:        users,
		tokens:       tokens,
		logger:       logger,
		cookieSecure: cookieSecure,
	}
}

// setSessionCookie кладёт JWT в HttpOnly-куку, чтобы вход переживал закрытие браузера.
// SameSite=Strict не даёт другим сайтам отправлять её вместе со своими запросами.
func (h *UserHandler) setSessionCookie(c *gin.Context, token string, maxAge int) {
	http.SetCookie(c.Writer, &http.Cookie{
		Name:     middleware.SessionCookie,
		Value:    token,
		Path:     "/",
		MaxAge:   maxAge,
		HttpOnly: true,
		Secure:   h.cookieSecure,
		SameSite: http.SameSiteStrictMode,
	})
}

// Logout удаляет куку сессии.
//
// POST /api/v1/auth/logout
func (h *UserHandler) Logout(c *gin.Context) {
	h.setSessionCookie(c, "", -1)
	c.Status(http.StatusNoContent)
}

type userResponse struct {
	ID          int64  `json:"id"`
	DisplayName string `json:"display_name"`
	ProfilePic  string `json:"profile_pic"`
}

func toUserResponse(u repository.User) userResponse {
	return userResponse{
		ID:          u.ID,
		DisplayName: u.DisplayName,
		ProfilePic:  u.ProfilePic,
	}
}

func toUserResponses(users []repository.User) []userResponse {
	out := make([]userResponse, 0, len(users)) // пустой список отдаётся как [], а не null
	for _, u := range users {
		out = append(out, toUserResponse(u))
	}
	return out
}

// Register создаёт пользователя.
//
// POST /api/v1/auth/register
func (h *UserHandler) Register(c *gin.Context) {
	requestID := middleware.GetRequestID(c)

	var req struct {
		DisplayName string `json:"display_name"`
		Username    string `json:"username"`
		Password    string `json:"password"`
	}
	if !bindJSON(c, &req) {
		return
	}

	id, err := h.users.Register(
		c.Request.Context(),
		req.DisplayName,
		req.Username,
		req.Password,
	)
	if err != nil {
		if errors.Is(err, service.ErrAlreadyExists) {
			response.ErrorResponseJSON(
				c,
				http.StatusConflict,
				"USERNAME_TAKEN",
				"Username is already taken",
				requestID,
			)
			return
		}
		handleServiceError(c, h.logger, err)
		return
	}

	response.JSON(c, http.StatusCreated, gin.H{"id": id}, requestID)
}

// Login проверяет логин и пароль и выдаёт токен.
//
// POST /api/v1/auth/login
func (h *UserHandler) Login(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	requestID := middleware.GetRequestID(c)

	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if !bindJSON(c, &req) {
		return
	}

	user, err := h.users.Login(c.Request.Context(), req.Username, req.Password)
	if err != nil {
		handleServiceError(c, h.logger, err)
		return
	}

	token, err := h.tokens.Issue(user.ID)
	if err != nil {
		h.logger.Error(
			"failed to issue token",
			"request_id", requestID,
			"error", err,
		)
		response.ErrorResponseJSON(
			c,
			http.StatusInternalServerError,
			"INTERNAL_ERROR",
			"Internal server error",
			requestID,
		)
		return
	}

	h.setSessionCookie(c, token, int(h.tokens.TTL().Seconds()))

	response.JSON(
		c,
		http.StatusOK,
		gin.H{
			"token": token,
			"user":  toUserResponse(user),
		},
		requestID,
	)
}

// UpdateMe меняет отображаемое имя.
//
// PATCH /api/v1/me   {"display_name": "..."}
func (h *UserHandler) UpdateMe(c *gin.Context) {
	uid, ok := currentUID(c)
	if !ok {
		return
	}

	var req struct {
		DisplayName string `json:"display_name"`
	}
	if !bindJSON(c, &req) {
		return
	}

	if err := h.users.UpdateDisplayName(c.Request.Context(), uid, req.DisplayName); err != nil {
		handleServiceError(c, h.logger, err)
		return
	}

	c.Status(http.StatusNoContent)
}

// ChangePassword меняет пароль.
//
// PUT /api/v1/me/password   {"old_password": "...", "new_password": "..."}
func (h *UserHandler) ChangePassword(c *gin.Context) {
	uid, ok := currentUID(c)
	if !ok {
		return
	}

	var req struct {
		OldPassword string `json:"old_password"`
		NewPassword string `json:"new_password"`
	}
	if !bindJSON(c, &req) {
		return
	}

	err := h.users.ChangePassword(c.Request.Context(), uid, req.OldPassword, req.NewPassword)
	if err != nil {
		h.respondWrongPasswordOr(c, err)
		return
	}

	c.Status(http.StatusNoContent)
}

// DeleteMe удаляет аккаунт после подтверждения паролем.
//
// POST /api/v1/me/delete   {"password": "..."}
//
// POST, а не DELETE: тело у DELETE-запросов часто вырезают прокси.
func (h *UserHandler) DeleteMe(c *gin.Context) {
	uid, ok := currentUID(c)
	if !ok {
		return
	}

	var req struct {
		Password string `json:"password"`
	}
	if !bindJSON(c, &req) {
		return
	}

	if err := h.users.DeleteAccount(c.Request.Context(), uid, req.Password); err != nil {
		h.respondWrongPasswordOr(c, err)
		return
	}

	h.setSessionCookie(c, "", -1)
	c.Status(http.StatusNoContent)
}

// respondWrongPasswordOr: неверный пароль при смене пароля или удалении отдаём как 403, а не 401,
// иначе фронтенд может решить, что сессия истекла, и разлогинить пользователя.
func (h *UserHandler) respondWrongPasswordOr(c *gin.Context, err error) {
	if errors.Is(err, service.ErrInvalidCredentials) {
		response.ErrorResponseJSON(
			c,
			http.StatusForbidden,
			"WRONG_PASSWORD",
			"Wrong password",
			middleware.GetRequestID(c),
		)
		return
	}
	handleServiceError(c, h.logger, err)
}
