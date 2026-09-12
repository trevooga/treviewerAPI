package middleware

import (
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

const RequestIDHeader = "X-Request-ID"

const RequestIDKey = "request_id"

// RequestID добавляет уникальный идентификатор каждому HTTP-запросу.
//
// Если клиент уже передал X-Request-ID, мы можем использовать его.
// Однако доверять произвольному ID от клиента полностью не стоит,
// поэтому в дальнейшем можно добавить валидацию его формата.
func RequestID() gin.HandlerFunc {
	return func(c *gin.Context) {
		requestID := c.GetHeader(RequestIDHeader)

		if requestID == "" {
			requestID = uuid.NewString()
		}

		// Сохраняем ID внутри Gin context.
		c.Set(RequestIDKey, requestID)

		// Возвращаем ID клиенту.
		c.Header(RequestIDHeader, requestID)

		c.Next()
	}
}

// GetRequestID получает request ID из текущего Gin context.
func GetRequestID(c *gin.Context) string {
	value, exists := c.Get(RequestIDKey)

	if !exists {
		return ""
	}

	requestID, ok := value.(string)

	if !ok {
		return ""
	}

	return requestID
}
