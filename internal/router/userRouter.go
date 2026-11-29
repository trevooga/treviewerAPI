package router

import (
	"github.com/gin-gonic/gin"

	"cinema-api/internal/auth"
	"cinema-api/internal/handler"
	"cinema-api/internal/middleware"
	"cinema-api/internal/service"
)

// UserHandlers — хендлеры пользователей, профилей, соцфункций и сообщений.
type UserHandlers struct {
	User     *handler.UserHandler
	Social   *handler.SocialHandler
	Profile  *handler.ProfileHandler
	Messages *handler.MessageHandler
	Events   *handler.EventHandler
}

// RegisterUserRoutes добавляет маршруты пользователей и соцфункций в группу /api/v1.
// Вызывайте из Setup, рядом с группой movies.
func RegisterUserRoutes(
	api *gin.RouterGroup,
	h UserHandlers,
	tokens *auth.TokenManager,
	authLimiter *middleware.RateLimiter,
) {
	authRequired := middleware.RequireAuth(tokens)
	authOptional := middleware.OptionalAuth(tokens)

	// ---------------------------------------------------------
	// AUTH (публичные, со строгим лимитом запросов)
	// ---------------------------------------------------------

	authGroup := api.Group("/auth", authLimiter.Middleware())
	{
		authGroup.POST("/register", h.User.Register)
		authGroup.POST("/login", h.User.Login)
		authGroup.POST("/logout", h.User.Logout)
	}

	// ---------------------------------------------------------
	// ПУБЛИЧНЫЕ (гостю видно всё, кроме кнопки «Сообщение»)
	// ---------------------------------------------------------

	users := api.Group("/users")
	{
		users.GET("/search", authRequired, h.Profile.SearchUsers)
		users.GET("/:id", authOptional, h.Profile.GetUser)
		users.GET("/:id/avatar", h.Profile.GetMedia(service.MediaAvatar))
		users.GET("/:id/banner", h.Profile.GetMedia(service.MediaBanner))
		users.GET("/:id/reviews", h.Profile.ListUserReviews)
		users.GET("/:id/tags", h.Profile.ListUserTags)
		users.GET("/:id/public-key", authRequired, h.Profile.GetPublicKey)
	}

	// Внимание: параметр здесь обязан называться :id, как и у остальных
	// маршрутов /movies/:id/..., иначе gin упадёт с ошибкой конфликта wildcard.
	api.GET("/movies/:id/comments", h.Social.ListComments)

	// ---------------------------------------------------------
	// КОММЕНТАРИИ (нужен вход)
	// ---------------------------------------------------------

	api.POST("/movies/:id/comments", authRequired, h.Social.AddComment)

	comments := api.Group("/comments", authRequired)
	{
		comments.PATCH("/:id", h.Social.EditComment)
		comments.DELETE("/:id", h.Social.DeleteComment)
	}

	// ---------------------------------------------------------
	// ТЕКУЩИЙ ПОЛЬЗОВАТЕЛЬ (нужен вход)
	// ---------------------------------------------------------

	me := api.Group("/me", authRequired)
	{
		me.GET("", h.Profile.GetMe)
		me.PATCH("", h.User.UpdateMe)
		me.PATCH("/settings", h.Profile.UpdateSettings)
		me.PUT("/password", h.User.ChangePassword)
		me.POST("/delete", h.User.DeleteMe)

		me.PUT("/media/:kind", h.Profile.PutMedia)
		me.DELETE("/media/:kind", h.Profile.DeleteMedia)

		me.GET("/keys", h.Profile.GetKeys)
		me.PUT("/keys", h.Profile.PutKeys)

		me.GET("/friends", h.Social.ListFriends)
		me.POST("/friends", h.Social.AddFriend)
		me.DELETE("/friends/:id", h.Social.RemoveFriend)

		me.GET("/favorites", h.Social.ListFavorites)
		me.PUT("/favorites/:artid", h.Social.AddFavorite)
		me.DELETE("/favorites/:artid", h.Social.RemoveFavorite)

		me.GET("/marks", h.Social.ListMarks)
		me.PUT("/marks/:artid", h.Social.SetMark)
		me.DELETE("/marks/:artid", h.Social.RemoveMark)

		me.GET("/reviews", h.Profile.ListMyReviews)
		me.GET("/reviews/:artid", h.Profile.GetMyReview)
		me.PUT("/reviews/:artid", h.Profile.PutReview)
		me.DELETE("/reviews/:artid", h.Profile.DeleteReview)

		me.PUT("/tags/:artid", h.Profile.PutTag)
		me.DELETE("/tags/:artid", h.Profile.DeleteTag)

		me.GET("/conversations", h.Messages.Conversations)
		me.GET("/events", h.Events.Stream)
		me.GET("/conversations/:id/messages", h.Messages.ListMessages)
		me.POST("/conversations/:id/messages", h.Messages.Send)
		me.POST("/conversations/:id/read", h.Messages.MarkRead)

		me.GET("/messages/updates", h.Messages.Updates)
		me.PATCH("/messages/:id", h.Messages.Edit)
		me.DELETE("/messages/:id", h.Messages.Delete)
	}
}
