package response

import "github.com/gin-gonic/gin"

// Success представляет успешный ответ API.
type Success struct {
	Data      any    `json:"data"`
	RequestID string `json:"request_id"`
}

// Error представляет ошибку API.
type Error struct {
	Code      string `json:"code"`
	Message   string `json:"message"`
	RequestID string `json:"request_id"`
}

// ErrorResponse является общей оболочкой ошибки.
type ErrorResponse struct {
	Error Error `json:"error"`
}

// JSON отправляет успешный JSON-ответ.
func JSON(
	c *gin.Context,
	status int,
	data any,
	requestID string,
) {
	c.JSON(status, Success{
		Data:      data,
		RequestID: requestID,
	})
}

// ErrorResponseJSON отправляет ошибку
// в едином формате API.
func ErrorResponseJSON(
	c *gin.Context,
	status int,
	code string,
	message string,
	requestID string,
) {
	c.JSON(status, ErrorResponse{
		Error: Error{
			Code:      code,
			Message:   message,
			RequestID: requestID,
		},
	})
}
