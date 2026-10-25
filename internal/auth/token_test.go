package auth

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const testSecret = "test-secret-that-is-at-least-32-bytes-long"

func TestNewTokenManagerRejectsShortSecret(t *testing.T) {
	if _, err := NewTokenManager("short", time.Hour); err == nil {
		t.Fatal("expected error for short secret")
	}
}

func TestIssueAndParse(t *testing.T) {
	m, err := NewTokenManager(testSecret, time.Hour)
	if err != nil {
		t.Fatal(err)
	}

	token, err := m.Issue(42)
	if err != nil {
		t.Fatal(err)
	}

	uid, err := m.Parse(token)
	if err != nil || uid != 42 {
		t.Fatalf("Parse() = %d, %v; want 42, nil", uid, err)
	}
}

func TestParseRejectsForeignAndBrokenTokens(t *testing.T) {
	m, _ := NewTokenManager(testSecret, time.Hour)
	other, _ := NewTokenManager(strings.Repeat("x", 40), time.Hour)

	foreign, _ := other.Issue(1)

	for _, tok := range []string{"", "not-a-jwt", foreign} {
		if _, err := m.Parse(tok); !errors.Is(err, ErrInvalidToken) {
			t.Fatalf("Parse(%q) err = %v, want ErrInvalidToken", tok, err)
		}
	}
}

func TestNonPositiveTTLFallsBackToDefault(t *testing.T) {
	m, err := NewTokenManager(testSecret, -time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if m.ttl != 24*time.Hour {
		t.Fatalf("ttl = %v, want 24h", m.ttl)
	}
}

func TestParseRejectsExpiredToken(t *testing.T) {
	m, _ := NewTokenManager(testSecret, time.Hour)

	past := time.Now().Add(-time.Hour)
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.RegisteredClaims{
		Subject:   "7",
		ExpiresAt: jwt.NewNumericDate(past),
	}).SignedString([]byte(testSecret))
	if err != nil {
		t.Fatal(err)
	}

	if _, err := m.Parse(token); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("expired token err = %v, want ErrInvalidToken", err)
	}
}

func TestParseRejectsTokenWithoutExpiry(t *testing.T) {
	m, _ := NewTokenManager(testSecret, time.Hour)

	token, _ := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.RegisteredClaims{
		Subject: "7",
	}).SignedString([]byte(testSecret))

	if _, err := m.Parse(token); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("token without exp err = %v, want ErrInvalidToken", err)
	}
}
