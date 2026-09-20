package service

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"

	"cinema-api/internal/repository"
)

// Ошибки, которые хендлеры превращают в HTTP-статусы:
// ErrInvalidInput -> 400, ErrInvalidCredentials -> 401,
// ErrNotFound -> 404, ErrAlreadyExists -> 409.
// Если в пакете service уже есть ErrNotFound (например, для фильмов), переименуйте одну из них.
var (
	ErrInvalidInput       = errors.New("invalid input")
	ErrInvalidCredentials = errors.New("invalid username or password")
	ErrNotFound           = repository.ErrNotFound
	ErrAlreadyExists      = repository.ErrAlreadyExists
)

const (
	maxDisplayNameLen = 50
	maxCommentLen     = 300
	maxProfilePicLen  = 512
	minPasswordLen    = 8
	maxPasswordBytes  = 72 // ограничение bcrypt

	minMark = 1
	maxMark = 10

	defaultLimit = 20
	maxLimit     = 100
)

var usernameRe = regexp.MustCompile(`^[a-z0-9_]{3,32}$`)

func invalid(msg string) error {
	return fmt.Errorf("%w: %s", ErrInvalidInput, msg)
}

func validateIDs(ids ...int64) error {
	for _, id := range ids {
		if id <= 0 {
			return invalid("id must be positive")
		}
	}
	return nil
}

func normalizeUsername(username string) string {
	return strings.ToLower(strings.TrimSpace(username))
}

func validateUsername(username string) (string, error) {
	username = normalizeUsername(username)
	if !usernameRe.MatchString(username) {
		return "", invalid("username must be 3-32 characters: latin letters, digits and underscore")
	}
	return username, nil
}

func validateDisplayName(name string) (string, error) {
	name = strings.TrimSpace(name)
	n := utf8.RuneCountInString(name)
	if n < 1 || n > maxDisplayNameLen {
		return "", invalid(fmt.Sprintf("display name must be 1-%d characters", maxDisplayNameLen))
	}
	return name, nil
}

func validatePassword(password string) error {
	if utf8.RuneCountInString(password) < minPasswordLen {
		return invalid(fmt.Sprintf("password must be at least %d characters", minPasswordLen))
	}
	if len(password) > maxPasswordBytes {
		return invalid(fmt.Sprintf("password must be at most %d bytes", maxPasswordBytes))
	}
	return nil
}

func validateProfilePic(path string) (string, error) {
	path = strings.TrimSpace(path)
	if path == "" || len(path) > maxProfilePicLen {
		return "", invalid(fmt.Sprintf("profile picture path must be 1-%d bytes", maxProfilePicLen))
	}
	return path, nil
}

func validateComment(text string) (string, error) {
	text = strings.TrimSpace(text)
	n := utf8.RuneCountInString(text) // VARCHAR(300) считает символы, а не байты
	if n < 1 || n > maxCommentLen {
		return "", invalid(fmt.Sprintf("comment must be 1-%d characters", maxCommentLen))
	}
	return text, nil
}

func validateMark(mark int) error {
	if mark < minMark || mark > maxMark {
		return invalid(fmt.Sprintf("mark must be between %d and %d", minMark, maxMark))
	}
	return nil
}

func normalizePage(limit, offset int) (int, int) {
	if limit <= 0 {
		limit = defaultLimit
	}
	if limit > maxLimit {
		limit = maxLimit
	}
	if offset < 0 {
		offset = 0
	}
	return limit, offset
}
