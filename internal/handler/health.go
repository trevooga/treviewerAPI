package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"cinema-api/internal/middleware"
	"cinema-api/internal/response"
)

type HealthHandler struct{}

func NewHealthHandler() *HealthHandler {
	return &HealthHandler{}
}

// Health проверяет, что API запущено и способно принимать запросы.
func (h *HealthHandler) Health(c *gin.Context) {
	response.JSON(
		c,
		http.StatusOK,
		gin.H{
			"status": "ok",
		},
		middleware.GetRequestID(c),
	)
}
