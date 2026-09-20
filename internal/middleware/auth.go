package middleware

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"cinema-api/internal/auth"
	"cinema-api/internal/response"
)

const userIDKey = "user_id"

// RequireAuth пропускает запрос только с валидным заголовком
// Authorization: Bearer <token> и кладёт id пользователя в контекст.
// Достать его можно через GetUserID.
func RequireAuth(tokens *auth.TokenManager) gin.HandlerFunc {
	return func(c *gin.Context) {
		token, ok := strings.CutPrefix(c.GetHeader("Authorization"), "Bearer ")
		if !ok || token == "" {
			abortUnauthorized(c)
			return
		}

		uid, err := tokens.Parse(token)
		if err != nil {
			abortUnauthorized(c)
			return
		}

		c.Set(userIDKey, uid)
		c.Next()
	}
}

// GetUserID возвращает id пользователя, положенный RequireAuth.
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
