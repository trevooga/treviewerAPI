package middleware

import "github.com/gin-gonic/gin"

// SecurityHeaders добавляет базовые HTTP security headers.
//
// Эти заголовки не заменяют authentication, authorization,
// rate limiting и другие механизмы безопасности.
//
// Они защищают от ряда распространённых классов атак
// и неправильного поведения браузеров.
func SecurityHeaders() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header(
			"X-Content-Type-Options",
			"nosniff",
		)

		c.Header(
			"X-Frame-Options",
			"DENY",
		)

		c.Header(
			"Referrer-Policy",
			"strict-origin-when-cross-origin",
		)

		c.Header(
			"Permissions-Policy",
			"camera=(), microphone=(), geolocation=()",
		)

		c.Next()
	}
}
