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

const qAddMessage = `INSERT INTO m_messages (sender, recipient, ciphertext, iv, created_at, updated_at)
	VALUES ($1, $2, $3, $4, statement_timestamp(), $5) RETURNING ` + messageColumns

const qEditMessage = `UPDATE m_messages SET ciphertext = $1, iv = $2, edited_at = statement_timestamp(), updated_at = $5
	WHERE id = $3 AND sender = $4 AND NOT deleted RETURNING ` + messageColumns

// Удалённое сообщение остаётся «надгробием» без шифротекста, чтобы собеседник узнал об удалении.
const qDeleteMessage = `UPDATE m_messages SET ciphertext = '', iv = '', deleted = true, updated_at = $3
	WHERE id = $1 AND sender = $2 AND NOT deleted`

const qMessageRecipient = `SELECT recipient FROM m_messages WHERE id = $1 AND sender = $2 AND NOT deleted`

const qLockMessageParticipants = `SELECT id FROM u_credentials
	WHERE id IN ($1, $2) ORDER BY id FOR NO KEY UPDATE`

const qNextMessageUpdate = `SELECT GREATEST(
	clock_timestamp(),
	(SELECT updated_at FROM m_messages WHERE sender = $1 ORDER BY updated_at DESC LIMIT 1),
	(SELECT updated_at FROM m_messages WHERE recipient = $1 ORDER BY updated_at DESC LIMIT 1),
	(SELECT updated_at FROM m_messages WHERE sender = $2 ORDER BY updated_at DESC LIMIT 1),
	(SELECT updated_at FROM m_messages WHERE recipient = $2 ORDER BY updated_at DESC LIMIT 1)
) + interval '1 microsecond'`

const qHasConversation = `SELECT EXISTS (SELECT 1 FROM m_messages
	WHERE (sender = $1 AND recipient = $2) OR (sender = $2 AND recipient = $1))`

const qListMessages = `SELECT ` + messageColumns + ` FROM m_messages
	WHERE LEAST(sender, recipient) = LEAST($1::bigint, $2::bigint)
	  AND GREATEST(sender, recipient) = GREATEST($1::bigint, $2::bigint)
	  AND id < $3
	ORDER BY id DESC
	LIMIT $4`

const qMarkRead = `UPDATE m_messages SET read_at = statement_timestamp(), updated_at = $3
	WHERE recipient = $1 AND sender = $2 AND read_at IS NULL AND NOT deleted`

const qHasUnread = `SELECT EXISTS (SELECT 1 FROM m_messages
	WHERE recipient = $1 AND sender = $2 AND read_at IS NULL AND NOT deleted)`

const qMessageUpdates = `SELECT ` + messageColumns + ` FROM m_messages
	WHERE (sender = $1 OR recipient = $1) AND updated_at > $2
	ORDER BY updated_at, id
	LIMIT $3`

const qMessageUpdatesAfter = `SELECT ` + messageColumns + ` FROM m_messages
	WHERE (sender = $1 OR recipient = $1) AND updated_at >= $2
	  AND (updated_at, id) > ($2::timestamptz, $3::bigint)
	ORDER BY updated_at, id
	LIMIT $4`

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
	var m Message
	err := r.writeMessage(ctx, sender, recipient, 0, func(tx pgx.Tx, updatedAt time.Time) error {
		var err error
		m, err = oneMessage(ctx, tx, qAddMessage, sender, recipient, ciphertext, iv, updatedAt)
		return err
	})
	if err != nil {
		return Message{}, fmt.Errorf("add message: %w", mapErr(err))
	}
	return m, nil
}

// EditMessage меняет только своё неудалённое сообщение.
func (r *Repo) EditMessage(ctx context.Context, id, sender int64, ciphertext, iv string) (Message, error) {
	var m Message
	err := r.writeMessage(ctx, sender, 0, id, func(tx pgx.Tx, updatedAt time.Time) error {
		var err error
		m, err = oneMessage(ctx, tx, qEditMessage, ciphertext, iv, id, sender, updatedAt)
		return err
	})
	if err != nil {
		return Message{}, fmt.Errorf("edit message: %w", mapErr(err))
	}
	return m, nil
}

func (r *Repo) DeleteMessage(ctx context.Context, id, sender int64) error {
	err := r.writeMessage(ctx, sender, 0, id, func(tx pgx.Tx, updatedAt time.Time) error {
		tag, err := tx.Exec(ctx, qDeleteMessage, id, sender, updatedAt)
		if err == nil && tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		return err
	})
	if err != nil {
		return fmt.Errorf("delete message: %w", mapErr(err))
	}
	return nil
}

func oneMessage(ctx context.Context, tx pgx.Tx, query string, args ...any) (Message, error) {
	rows, err := tx.Query(ctx, query, args...)
	if err != nil {
		return Message{}, err
	}
	return pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[Message])
}

// Lock both participants before touching messages. Changes for a shared user
// commit in cursor order, even if separate API instances write them concurrently.
func (r *Repo) writeMessage(ctx context.Context, uid, peer, id int64, mutate func(pgx.Tx, time.Time) error) error {
	return pgx.BeginTxFunc(ctx, r.pool, pgx.TxOptions{IsoLevel: pgx.ReadCommitted}, func(tx pgx.Tx) error {
		if id != 0 {
			if err := tx.QueryRow(ctx, qMessageRecipient, id, uid).Scan(&peer); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, qLockMessageParticipants, uid, peer); err != nil {
			return err
		}
		var updatedAt time.Time
		if err := tx.QueryRow(ctx, qNextMessageUpdate, uid, peer).Scan(&updatedAt); err != nil {
			return err
		}
		return mutate(tx, updatedAt)
	})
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
	// An empty dialog need not lock the peer's user row.
	var unread bool
	if err := r.pool.QueryRow(ctx, qHasUnread, uid, peer).Scan(&unread); err != nil {
		return fmt.Errorf("check unread messages: %w", err)
	}
	if !unread {
		return nil
	}

	err := r.writeMessage(ctx, uid, peer, 0, func(tx pgx.Tx, updatedAt time.Time) error {
		_, err := tx.Exec(ctx, qMarkRead, uid, peer, updatedAt)
		return err
	})
	if err != nil {
		return fmt.Errorf("mark read: %w", err)
	}
	return nil
}

// MessageUpdates — новые, изменённые, прочитанные и удалённые сообщения после since.
func (r *Repo) MessageUpdates(ctx context.Context, uid int64, since time.Time, afterID int64, limit int) ([]Message, error) {
	if afterID == 0 {
		return list(ctx, r, "message updates", pgx.RowToStructByName[Message], qMessageUpdates, uid, since, limit)
	}
	return list(ctx, r, "message updates", pgx.RowToStructByName[Message], qMessageUpdatesAfter, uid, since, afterID, limit)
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
