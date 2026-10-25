package middleware

import (
	"strings"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
)

// CORS создаёт middleware для Cross-Origin Resource Sharing.
//
// Важно:
// CORS не является механизмом аутентификации или авторизации.
// Он в первую очередь управляет тем, какие браузерные приложения
// могут выполнять cross-origin запросы к нашему API.
func CORS(allowedOrigins string) gin.HandlerFunc {
	origins := parseOrigins(allowedOrigins)

	config := cors.Config{
		AllowOrigins: origins,

		// Разрешаем только необходимые HTTP методы.
		AllowMethods: []string{
			"GET",
			"POST",
			"PUT",
			"PATCH",
			"DELETE",
			"OPTIONS",
		},

		// Заголовки, которые клиент может отправлять.
		AllowHeaders: []string{
			"Origin",
			"Content-Type",
			"Accept",
			"Authorization",
			"X-Request-ID",
			"X-Requested-With",
		},

		// Заголовки, доступные JavaScript-коду браузера.
		ExposeHeaders: []string{
			"X-Request-ID",
		},

		// Позволяем браузеру кешировать результат
		// CORS preflight некоторое время.
		MaxAge: 12 * 60 * 60,
	}

	return cors.New(config)
}

// parseOrigins преобразует строку:
//
// http://localhost:3000,https://cinema.example.com
//
// в:
//
//	[]string{
//	    "http://localhost:3000",
//	    "https://cinema.example.com",
//	}
func parseOrigins(value string) []string {
	if value == "" {
		return []string{}
	}

	parts := strings.Split(value, ",")

	origins := make([]string, 0, len(parts))

	for _, part := range parts {
		origin := strings.TrimSpace(part)

		if origin != "" {
			origins = append(origins, origin)
		}
	}

	return origins
}
