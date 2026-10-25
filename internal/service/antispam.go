package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"
)

// ErrTooManyRequests — пользователь превысил лимит действий.
var ErrTooManyRequests = errors.New("too many requests")

// RateLimitError несёт время, через которое действие снова станет доступно.
type RateLimitError struct {
	Action     string
	RetryAfter time.Duration
}

func (e *RateLimitError) Error() string {
	return fmt.Sprintf("%s: rate limit, retry after %s", e.Action, e.RetryAfter.Round(time.Second))
}

func (e *RateLimitError) Unwrap() error { return ErrTooManyRequests }

// Limiter — счётчик фиксированного окна (Redis в production, память в тестах и при сбое Redis).
type Limiter interface {
	Allow(ctx context.Context, key string, limit int, window time.Duration) (bool, time.Duration, error)
}

// Action — вид действия пользователя, у каждого свой набор окон.
type Action string

const (
	ActionSendMessage  Action = "msg_send"
	ActionNewDialog    Action = "msg_new_dialog"
	ActionEditMessage  Action = "msg_edit"
	ActionComment      Action = "comment"
	ActionUpload       Action = "upload"
	ActionProfileWrite Action = "profile_write"
	ActionSearchUsers  Action = "user_search"
	ActionKeys         Action = "keys"
)

type window struct {
	limit  int
	period time.Duration
}

// Лимиты подобраны под живое общение: короткая очередь из нескольких сообщений
// проходит, а поток в сотни сообщений режется на первых секундах.
var antispamRules = map[Action][]window{
	ActionSendMessage:  {{5, 10 * time.Second}, {40, time.Minute}, {600, 24 * time.Hour}},
	ActionNewDialog:    {{15, 24 * time.Hour}},
	ActionEditMessage:  {{10, time.Minute}, {60, time.Hour}},
	ActionComment:      {{5, time.Minute}, {60, time.Hour}},
	ActionUpload:       {{10, time.Hour}},
	ActionProfileWrite: {{30, time.Minute}},
	ActionSearchUsers:  {{30, time.Minute}},
	ActionKeys:         {{10, time.Hour}},
}

// Antispam проверяет лимиты действий пользователя.
type Antispam struct {
	limiter  Limiter
	fallback Limiter
	logger   *slog.Logger
}

// NewAntispam: если основной limiter (Redis) недоступен, используется счётчик в памяти,
// чтобы защита не отключалась вместе с Redis.
func NewAntispam(limiter Limiter, logger *slog.Logger) *Antispam {
	return &Antispam{limiter: limiter, fallback: NewMemoryLimiter(), logger: logger}
}

// Check учитывает действие и возвращает *RateLimitError, если лимит исчерпан.
func (a *Antispam) Check(ctx context.Context, action Action, uid int64) error {
	for _, w := range antispamRules[action] {
		key := fmt.Sprintf("%s:%d:%d", action, uid, int64(w.period/time.Second))

		ok, retry, err := a.allow(ctx, key, w)
		if err != nil {
			return err
		}
		if !ok {
			return &RateLimitError{Action: string(action), RetryAfter: retry}
		}
	}
	return nil
}

func (a *Antispam) allow(ctx context.Context, key string, w window) (bool, time.Duration, error) {
	if a.limiter != nil {
		ok, retry, err := a.limiter.Allow(ctx, key, w.limit, w.period)
		if err == nil {
			return ok, retry, nil
		}
		if a.logger != nil {
			a.logger.Warn("antispam limiter unavailable, using memory fallback", "error", err)
		}
	}
	return a.fallback.Allow(ctx, key, w.limit, w.period)
}

// MemoryLimiter — счётчик фиксированного окна в памяти процесса.
type MemoryLimiter struct {
	mu      sync.Mutex
	buckets map[string]*memoryBucket
	now     func() time.Time
}

type memoryBucket struct {
	count int
	reset time.Time
}

func NewMemoryLimiter() *MemoryLimiter {
	return &MemoryLimiter{buckets: map[string]*memoryBucket{}, now: time.Now}
}

func (m *MemoryLimiter) Allow(_ context.Context, key string, limit int, period time.Duration) (bool, time.Duration, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	now := m.now()
	b, ok := m.buckets[key]
	if !ok || !now.Before(b.reset) {
		b = &memoryBucket{reset: now.Add(period)}
		m.buckets[key] = b
		m.gc(now)
	}

	b.count++
	return b.count <= limit, b.reset.Sub(now), nil
}

// gc убирает истёкшие окна, чтобы карта не росла бесконечно.
func (m *MemoryLimiter) gc(now time.Time) {
	if len(m.buckets) < 10000 {
		return
	}
	for k, b := range m.buckets {
		if !now.Before(b.reset) {
			delete(m.buckets, k)
		}
	}
}
