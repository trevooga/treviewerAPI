package handler

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"cinema-api/internal/middleware"
	"cinema-api/internal/response"
	"cinema-api/internal/service"
)

type VideoHandler struct {
	movieService *service.MovieService
	videoService *service.VideoService
}

func NewVideoHandler(
	movieService *service.MovieService,
	videoService *service.VideoService,
) *VideoHandler {
	return &VideoHandler{
		movieService: movieService,
		videoService: videoService,
	}
}

// GetPlayer возвращает URL видеоплеера для фильма.
//
// GET /api/v1/movies/:id/player
func (h *VideoHandler) GetPlayer(c *gin.Context) {
	requestID := middleware.GetRequestID(c)

	id, err := strconv.ParseInt(
		c.Param("id"),
		10,
		64,
	)

	if err != nil || id <= 0 {
		response.ErrorResponseJSON(
			c,
			http.StatusBadRequest,
			"INVALID_MOVIE_ID",
			"Movie ID must be a positive integer",
			requestID,
		)

		return
	}

	playerURL := h.videoService.GetPlayerURL(id)

	response.JSON(
		c,
		http.StatusOK,
		gin.H{
			"movie_id":   id,
			"player_url": playerURL,
		},
		requestID,
	)
}
