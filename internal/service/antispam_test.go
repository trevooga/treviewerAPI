package service

import (
	"context"
	"errors"
	"testing"
	"time"
)

type failingLimiter struct{}

func (failingLimiter) Allow(context.Context, string, int, time.Duration) (bool, time.Duration, error) {
	return false, 0, errors.New("redis down")
}

func TestAntispamBlocksBurstOfMessages(t *testing.T) {
	a := NewAntispam(NewMemoryLimiter(), nil)
	ctx := context.Background()

	for i := 0; i < 5; i++ {
		if err := a.Check(ctx, ActionSendMessage, 1); err != nil {
			t.Fatalf("message %d must pass: %v", i+1, err)
		}
	}

	err := a.Check(ctx, ActionSendMessage, 1)
	var limited *RateLimitError
	if !errors.As(err, &limited) || !errors.Is(err, ErrTooManyRequests) {
		t.Fatalf("6th message in 10s must be limited, got %v", err)
	}
	if limited.RetryAfter <= 0 || limited.RetryAfter > 10*time.Second {
		t.Fatalf("retry after = %v", limited.RetryAfter)
	}

	if err := a.Check(ctx, ActionSendMessage, 2); err != nil {
		t.Fatalf("other user must not be affected: %v", err)
	}
}

func TestAntispamFallsBackToMemoryWhenRedisFails(t *testing.T) {
	a := NewAntispam(failingLimiter{}, nil)
	ctx := context.Background()

	var err error
	for i := 0; i < 11; i++ {
		err = a.Check(ctx, ActionEditMessage, 7)
	}
	if !errors.Is(err, ErrTooManyRequests) {
		t.Fatalf("11th edit per minute must be limited even without Redis, got %v", err)
	}
}

func TestMemoryLimiterWindowResets(t *testing.T) {
	m := NewMemoryLimiter()
	now := time.Unix(1000, 0)
	m.now = func() time.Time { return now }
	ctx := context.Background()

	if ok, _, _ := m.Allow(ctx, "k", 1, time.Second); !ok {
		t.Fatal("first call must pass")
	}
	if ok, _, _ := m.Allow(ctx, "k", 1, time.Second); ok {
		t.Fatal("second call in window must fail")
	}
	now = now.Add(time.Second)
	if ok, _, _ := m.Allow(ctx, "k", 1, time.Second); !ok {
		t.Fatal("call after window must pass")
	}
}
