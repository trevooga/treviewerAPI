package kinopoisk

import "fmt"

// Error представляет ошибку, полученную от KinopoiskDev.
type Error struct {
	StatusCode int
	Message    string
}

func (e *Error) Error() string {
	return fmt.Sprintf(
		"kinopoisk API error: status=%d message=%s",
		e.StatusCode,
		e.Message,
	)
}
