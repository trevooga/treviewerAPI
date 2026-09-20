package router

import (
	"github.com/gin-gonic/gin"

	"cinema-api/internal/auth"
	"cinema-api/internal/handler"
	"cinema-api/internal/middleware"
)

// RegisterUserRoutes добавляет маршруты пользователей и соцфункций в группу /api/v1.
// Вызывайте из Setup, рядом с группой movies.
func RegisterUserRoutes(
	api *gin.RouterGroup,
	userHandler *handler.UserHandler,
	socialHandler *handler.SocialHandler,
	tokens *auth.TokenManager,
	authLimiter *middleware.RateLimiter,
) {
	authRequired := middleware.RequireAuth(tokens)

	// ---------------------------------------------------------
	// AUTH (публичные, со строгим лимитом запросов)
	// ---------------------------------------------------------

	authGroup := api.Group("/auth", authLimiter.Middleware())
	{
		authGroup.POST("/register", userHandler.Register)
		authGroup.POST("/login", userHandler.Login)
	}

	// ---------------------------------------------------------
	// ПУБЛИЧНЫЕ
	// ---------------------------------------------------------

	api.GET("/users/:id", userHandler.GetUser)

	// Внимание: параметр здесь обязан называться :id, как и у остальных
	// маршрутов /movies/:id/..., иначе gin упадёт с ошибкой конфликта wildcard.
	api.GET("/movies/:id/comments", socialHandler.ListComments)

	// ---------------------------------------------------------
	// КОММЕНТАРИИ (нужен токен)
	// ---------------------------------------------------------

	api.POST("/movies/:id/comments", authRequired, socialHandler.AddComment)

	comments := api.Group("/comments", authRequired)
	{
		comments.PATCH("/:id", socialHandler.EditComment)
		comments.DELETE("/:id", socialHandler.DeleteComment)
	}

	// ---------------------------------------------------------
	// ТЕКУЩИЙ ПОЛЬЗОВАТЕЛЬ (нужен токен)
	// ---------------------------------------------------------

	me := api.Group("/me", authRequired)
	{
		me.GET("", userHandler.GetMe)
		me.PATCH("", userHandler.UpdateMe)
		me.PUT("/password", userHandler.ChangePassword)
		me.POST("/delete", userHandler.DeleteMe)

		me.GET("/friends", socialHandler.ListFriends)
		me.POST("/friends", socialHandler.AddFriend)
		me.DELETE("/friends/:id", socialHandler.RemoveFriend)

		me.GET("/favorites", socialHandler.ListFavorites)
		me.PUT("/favorites/:artid", socialHandler.AddFavorite)
		me.DELETE("/favorites/:artid", socialHandler.RemoveFavorite)

		me.GET("/marks", socialHandler.ListMarks)
		me.PUT("/marks/:artid", socialHandler.SetMark)
		me.DELETE("/marks/:artid", socialHandler.RemoveMark)
	}
}
