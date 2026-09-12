package middleware

import (
	"net/http"
	"sync"
	"time"

	"github.com/gin-gonic/gin"

	"cinema-api/internal/response"
)

type visitor struct {
	count       int
	windowStart time.Time
}

type RateLimiter struct {
	mu sync.Mutex

	visitors map[string]*visitor

	maxRequests int
	window      time.Duration
}

func NewRateLimiter(
	maxRequests int,
	window time.Duration,
) *RateLimiter {

	return &RateLimiter{
		visitors: make(map[string]*visitor),

		maxRequests: maxRequests,
		window:      window,
	}
}

// Middleware возвращает Gin middleware,
// ограничивающий количество запросов от одного IP.
func (r *RateLimiter) Middleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		ip := c.ClientIP()

		if !r.allow(ip) {
			response.ErrorResponseJSON(
				c,
				http.StatusTooManyRequests,
				"RATE_LIMIT_EXCEEDED",
				"Too many requests",
				GetRequestID(c),
			)

			c.Abort()
			return
		}

		c.Next()
	}
}

func (r *RateLimiter) allow(ip string) bool {
	now := time.Now()

	r.mu.Lock()
	defer r.mu.Unlock()

	current, exists := r.visitors[ip]

	if !exists {
		r.visitors[ip] = &visitor{
			count:       1,
			windowStart: now,
		}

		return true
	}

	// Если текущее окно истекло,
	// начинаем новое.
	if now.Sub(current.windowStart) >= r.window {
		current.count = 1
		current.windowStart = now

		return true
	}

	// Лимит уже достигнут.
	if current.count >= r.maxRequests {
		return false
	}

	current.count++

	return true
}
