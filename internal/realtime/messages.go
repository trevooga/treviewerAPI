package realtime

import (
	"context"
	"errors"
	"log/slog"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

const (
	Channel              = "treviewer_message_events"
	AccountDeletedPrefix = "account-deleted:"

	maxConnections        = 1024
	maxConnectionsPerUser = 6
)

var (
	ErrUnavailable     = errors.New("message event source unavailable")
	ErrConnectionLimit = errors.New("message event connection limit reached")
)

type MessageEvents struct {
	mu     sync.Mutex
	active bool
	total  int
	users  map[int64]map[*Subscription]struct{}
}

type Subscription struct {
	changes chan struct{}
	done    chan struct{}
}

func (s *Subscription) Changes() <-chan struct{} { return s.changes }
func (s *Subscription) Done() <-chan struct{}    { return s.done }

func NewMessageEvents() *MessageEvents {
	return &MessageEvents{users: make(map[int64]map[*Subscription]struct{})}
}

func (m *MessageEvents) Subscribe(uid int64) (*Subscription, func(), error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if !m.active {
		return nil, nil, ErrUnavailable
	}
	group := m.users[uid]
	if m.total >= maxConnections || len(group) >= maxConnectionsPerUser {
		return nil, nil, ErrConnectionLimit
	}
	if group == nil {
		group = make(map[*Subscription]struct{})
		m.users[uid] = group
	}
	sub := &Subscription{changes: make(chan struct{}, 1), done: make(chan struct{})}
	group[sub] = struct{}{}
	m.total++

	return sub, func() {
		m.mu.Lock()
		defer m.mu.Unlock()
		group := m.users[uid]
		if _, ok := group[sub]; ok {
			m.close(uid, group, sub)
		}
	}, nil
}

func (m *MessageEvents) close(uid int64, group map[*Subscription]struct{}, sub *Subscription) {
	close(sub.done)
	delete(group, sub)
	m.total--
	if len(group) == 0 {
		delete(m.users, uid)
	}
}

func (m *MessageEvents) setActive(active bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.active = active
	if !active {
		for uid, group := range m.users {
			for sub := range group {
				m.close(uid, group, sub)
			}
		}
	}
}

func (m *MessageEvents) dispatch(payload string) {
	rawUID, accountDeleted := strings.CutPrefix(payload, AccountDeletedPrefix)
	uid, err := strconv.ParseInt(rawUID, 10, 64)
	if err != nil || uid <= 0 {
		return
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	group := m.users[uid]
	for sub := range group {
		if accountDeleted {
			m.close(uid, group, sub)
			continue
		}
		// A pending signal covers all changes since the previous read.
		select {
		case sub.changes <- struct{}{}:
		default:
		}
	}
}

// Run keeps one dedicated PostgreSQL session per API instance. A disconnected
// listener invalidates every subscription so clients reconcile after reconnect.
func (m *MessageEvents) Run(ctx context.Context, config *pgx.ConnConfig, logger *slog.Logger) {
	config = config.Copy()
	config.RuntimeParams["application_name"] = "treviewer-message-events"
	for ctx.Err() == nil {
		err := m.listen(ctx, config)
		if ctx.Err() != nil {
			return
		}
		logger.Warn("message event listener disconnected", "error", err)

		select {
		case <-ctx.Done():
			return
		case <-time.After(2 * time.Second):
		}
	}
}

func (m *MessageEvents) listen(ctx context.Context, config *pgx.ConnConfig) error {
	connectCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	conn, err := pgx.ConnectConfig(connectCtx, config)
	if err != nil {
		return err
	}
	defer func() {
		closeCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = conn.Close(closeCtx)
	}()

	if _, err := conn.Exec(connectCtx, "LISTEN "+Channel); err != nil {
		return err
	}
	m.setActive(true)
	defer m.setActive(false)

	for ctx.Err() == nil {
		waitCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
		notification, err := conn.WaitForNotification(waitCtx)
		waitErr := waitCtx.Err()
		cancel()
		if err == nil {
			m.dispatch(notification.Payload)
			continue
		}
		if waitErr != context.DeadlineExceeded || !pgconn.Timeout(err) {
			return err
		}

		pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		err = conn.Ping(pingCtx)
		cancel()
		if err != nil {
			return err
		}
	}
	return ctx.Err()
}
