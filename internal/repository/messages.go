package repository

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// Message — зашифрованное сообщение. Ciphertext и IV непрозрачны для сервера.
type Message struct {
	ID         int64      `db:"id"`
	Sender     int64      `db:"sender"`
	Recipient  int64      `db:"recipient"`
	Ciphertext string     `db:"ciphertext"`
	IV         string     `db:"iv"`
	CreatedAt  time.Time  `db:"created_at"`
	EditedAt   *time.Time `db:"edited_at"`
	ReadAt     *time.Time `db:"read_at"`
	Deleted    bool       `db:"deleted"`
	UpdatedAt  time.Time  `db:"updated_at"`
}

// Conversation — последнее сообщение диалога и число непрочитанных.
type Conversation struct {
	Peer        int64   `db:"peer"`
	Unread      int     `db:"unread"`
	LastMessage Message `db:"-"`
}

const messageColumns = `id, sender, recipient, ciphertext, iv, created_at, edited_at, read_at, deleted, updated_at`

const qAddMessage = `INSERT INTO m_messages (sender, recipient, ciphertext, iv)
	VALUES ($1, $2, $3, $4) RETURNING ` + messageColumns

const qEditMessage = `UPDATE m_messages SET ciphertext = $1, iv = $2, edited_at = now(), updated_at = clock_timestamp()
	WHERE id = $3 AND sender = $4 AND NOT deleted RETURNING ` + messageColumns

// Удалённое сообщение остаётся «надгробием» без шифротекста, чтобы собеседник узнал об удалении.
const qDeleteMessage = `UPDATE m_messages SET ciphertext = '', iv = '', deleted = true, updated_at = clock_timestamp()
	WHERE id = $1 AND sender = $2 AND NOT deleted`

const qHasConversation = `SELECT EXISTS (SELECT 1 FROM m_messages
	WHERE (sender = $1 AND recipient = $2) OR (sender = $2 AND recipient = $1))`

const qListMessages = `SELECT ` + messageColumns + ` FROM m_messages
	WHERE LEAST(sender, recipient) = LEAST($1::bigint, $2::bigint)
	  AND GREATEST(sender, recipient) = GREATEST($1::bigint, $2::bigint)
	  AND id < $3
	ORDER BY id DESC
	LIMIT $4`

const qMarkRead = `UPDATE m_messages SET read_at = now(), updated_at = clock_timestamp()
	WHERE recipient = $1 AND sender = $2 AND read_at IS NULL AND NOT deleted`

const qMessageUpdates = `SELECT ` + messageColumns + ` FROM m_messages
	WHERE (sender = $1 OR recipient = $1) AND updated_at > $2
	ORDER BY updated_at
	LIMIT $3`

const qLastMessages = `SELECT DISTINCT ON (peer) peer, ` + messageColumns + `
	FROM (
		SELECT CASE WHEN sender = $1 THEN recipient ELSE sender END AS peer, *
		FROM m_messages WHERE sender = $1 OR recipient = $1
	) m
	ORDER BY peer, id DESC`

const qUnreadCounts = `SELECT sender, count(*) FROM m_messages
	WHERE recipient = $1 AND read_at IS NULL AND NOT deleted
	GROUP BY sender`

func (r *Repo) AddMessage(ctx context.Context, sender, recipient int64, ciphertext, iv string) (Message, error) {
	rows, err := r.pool.Query(ctx, qAddMessage, sender, recipient, ciphertext, iv)
	if err != nil {
		return Message{}, fmt.Errorf("add message: %w", mapErr(err))
	}
	m, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[Message])
	if err != nil {
		return Message{}, fmt.Errorf("add message: %w", mapErr(err))
	}
	return m, nil
}

// EditMessage меняет только своё неудалённое сообщение.
func (r *Repo) EditMessage(ctx context.Context, id, sender int64, ciphertext, iv string) (Message, error) {
	rows, err := r.pool.Query(ctx, qEditMessage, ciphertext, iv, id, sender)
	if err != nil {
		return Message{}, fmt.Errorf("edit message: %w", err)
	}
	m, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[Message])
	if err != nil {
		return Message{}, fmt.Errorf("edit message: %w", mapErr(err))
	}
	return m, nil
}

func (r *Repo) DeleteMessage(ctx context.Context, id, sender int64) error {
	return r.execOne(ctx, "delete message", qDeleteMessage, id, sender)
}

func (r *Repo) HasConversation(ctx context.Context, a, b int64) (bool, error) {
	var ok bool
	if err := r.pool.QueryRow(ctx, qHasConversation, a, b).Scan(&ok); err != nil {
		return false, fmt.Errorf("has conversation: %w", err)
	}
	return ok, nil
}

// ListMessages отдаёт сообщения диалога от новых к старым, начиная с id < before.
func (r *Repo) ListMessages(ctx context.Context, uid, peer, before int64, limit int) ([]Message, error) {
	return list(ctx, r, "list messages", pgx.RowToStructByName[Message], qListMessages, uid, peer, before, limit)
}

func (r *Repo) MarkRead(ctx context.Context, uid, peer int64) error {
	if _, err := r.pool.Exec(ctx, qMarkRead, uid, peer); err != nil {
		return fmt.Errorf("mark read: %w", err)
	}
	return nil
}

// MessageUpdates — новые, изменённые, прочитанные и удалённые сообщения после since.
func (r *Repo) MessageUpdates(ctx context.Context, uid int64, since time.Time, limit int) ([]Message, error) {
	return list(ctx, r, "message updates", pgx.RowToStructByName[Message], qMessageUpdates, uid, since, limit)
}

func (r *Repo) ListConversations(ctx context.Context, uid int64) ([]Conversation, error) {
	rows, err := r.pool.Query(ctx, qLastMessages, uid)
	if err != nil {
		return nil, fmt.Errorf("list conversations: %w", err)
	}
	defer rows.Close()

	out := []Conversation{}
	for rows.Next() {
		var c Conversation
		m := &c.LastMessage
		if err := rows.Scan(&c.Peer, &m.ID, &m.Sender, &m.Recipient, &m.Ciphertext, &m.IV,
			&m.CreatedAt, &m.EditedAt, &m.ReadAt, &m.Deleted, &m.UpdatedAt); err != nil {
			return nil, fmt.Errorf("list conversations: %w", err)
		}
		out = append(out, c)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list conversations: %w", err)
	}

	unread, err := r.unreadCounts(ctx, uid)
	if err != nil {
		return nil, err
	}
	for i := range out {
		out[i].Unread = unread[out[i].Peer]
	}
	return out, nil
}

func (r *Repo) unreadCounts(ctx context.Context, uid int64) (map[int64]int, error) {
	rows, err := r.pool.Query(ctx, qUnreadCounts, uid)
	if err != nil {
		return nil, fmt.Errorf("unread counts: %w", err)
	}
	defer rows.Close()

	counts := map[int64]int{}
	for rows.Next() {
		var sender int64
		var n int
		if err := rows.Scan(&sender, &n); err != nil {
			return nil, fmt.Errorf("unread counts: %w", err)
		}
		counts[sender] = n
	}
	return counts, rows.Err()
}
