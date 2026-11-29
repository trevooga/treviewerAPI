package middleware

import (
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"cinema-api/internal/auth"
	"cinema-api/internal/response"
)

const (
	userIDKey        = "user_id"
	sessionExpiryKey = "session_expiry"

	// SessionCookie — HttpOnly-кука с JWT. JavaScript страницы её не видит.
	SessionCookie = "treviewer_session"

	// CSRFHeader обязателен для изменяющих запросов с кукой. Чужой сайт не может
	// добавить свой заголовок без CORS-разрешения, поэтому подделать запрос не выйдет.
	CSRFHeader = "X-Requested-With"
	CSRFValue  = "treviewer"
)

// RequireAuth пропускает запрос только с валидной сессией и кладёт id пользователя
// в контекст. Сессия берётся из заголовка Authorization: Bearer <token>
// или из куки treviewer_session. Достать id можно через GetUserID.
func RequireAuth(tokens *auth.TokenManager) gin.HandlerFunc {
	return func(c *gin.Context) {
		uid, expiry, ok := authenticate(c, tokens)
		if !ok {
			abortUnauthorized(c)
			return
		}

		c.Set(userIDKey, uid)
		c.Set(sessionExpiryKey, expiry)
		c.Next()
	}
}

// OptionalAuth определяет пользователя, если сессия есть, но пускает и гостей.
func OptionalAuth(tokens *auth.TokenManager) gin.HandlerFunc {
	return func(c *gin.Context) {
		if uid, _, ok := authenticate(c, tokens); ok {
			c.Set(userIDKey, uid)
		}
		c.Next()
	}
}

func authenticate(c *gin.Context, tokens *auth.TokenManager) (int64, time.Time, bool) {
	if token, ok := strings.CutPrefix(c.GetHeader("Authorization"), "Bearer "); ok && token != "" {
		uid, expiry, err := tokens.ParseSession(token)
		return uid, expiry, err == nil
	}

	token, err := c.Cookie(SessionCookie)
	if err != nil || token == "" {
		return 0, time.Time{}, false
	}
	if !isSafeMethod(c.Request.Method) && c.GetHeader(CSRFHeader) != CSRFValue {
		return 0, time.Time{}, false
	}

	uid, expiry, err := tokens.ParseSession(token)
	return uid, expiry, err == nil
}

func GetSessionExpiry(c *gin.Context) time.Time {
	return c.GetTime(sessionExpiryKey)
}

func isSafeMethod(method string) bool {
	return method == http.MethodGet || method == http.MethodHead || method == http.MethodOptions
}

// GetUserID возвращает id пользователя, положенный RequireAuth или OptionalAuth.
func GetUserID(c *gin.Context) (int64, bool) {
	value, exists := c.Get(userIDKey)
	if !exists {
		return 0, false
	}
	uid, ok := value.(int64)
	return uid, ok
}

func abortUnauthorized(c *gin.Context) {
	c.Header("WWW-Authenticate", "Bearer")
	response.ErrorResponseJSON(
		c,
		http.StatusUnauthorized,
		"UNAUTHORIZED",
		"Authentication required",
		GetRequestID(c),
	)
	c.Abort()
}
