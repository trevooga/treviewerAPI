package auth

import (
	"errors"
	"strconv"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const minSecretLen = 32

var ErrInvalidToken = errors.New("invalid token")

type TokenManager struct {
	secret []byte
	ttl    time.Duration
}

// NewTokenManager: secret должен быть случайным (от 32 байт) и отличаться от USERNAME_HASH_KEY.
func NewTokenManager(secret string, ttl time.Duration) (*TokenManager, error) {
	if len(secret) < minSecretLen {
		return nil, errors.New("jwt secret must be at least 32 bytes")
	}
	if ttl <= 0 {
		ttl = 24 * time.Hour
	}
	return &TokenManager{secret: []byte(secret), ttl: ttl}, nil
}

// TTL — срок жизни выпускаемых токенов.
func (m *TokenManager) TTL() time.Duration {
	return m.ttl
}

// Issue выпускает подписанный токен, в котором лежит только id пользователя и срок действия.
func (m *TokenManager) Issue(uid int64) (string, error) {
	now := time.Now()
	claims := jwt.RegisteredClaims{
		Subject:   strconv.FormatInt(uid, 10),
		IssuedAt:  jwt.NewNumericDate(now),
		ExpiresAt: jwt.NewNumericDate(now.Add(m.ttl)),
	}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(m.secret)
}

// Parse проверяет подпись и срок действия и возвращает id пользователя.
func (m *TokenManager) Parse(tokenStr string) (int64, error) {
	uid, _, err := m.ParseSession(tokenStr)
	return uid, err
}

// ParseSession also returns the expiry so long-lived requests can enforce it.
func (m *TokenManager) ParseSession(tokenStr string) (int64, time.Time, error) {
	var claims jwt.RegisteredClaims

	token, err := jwt.ParseWithClaims(
		tokenStr,
		&claims,
		func(t *jwt.Token) (any, error) { return m.secret, nil },
		jwt.WithValidMethods([]string{"HS256"}), // защита от подмены алгоритма
	)
	if err != nil || !token.Valid {
		return 0, time.Time{}, ErrInvalidToken
	}
	if claims.ExpiresAt == nil { // токены без срока действия не принимаем
		return 0, time.Time{}, ErrInvalidToken
	}

	uid, err := strconv.ParseInt(claims.Subject, 10, 64)
	if err != nil || uid <= 0 {
		return 0, time.Time{}, ErrInvalidToken
	}
	return uid, claims.ExpiresAt.Time, nil
}
