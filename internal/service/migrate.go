package service

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var schema = []string{
	// 1. Пользователи
	`CREATE TABLE IF NOT EXISTS u_credentials (
		id          BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
		display_name TEXT NOT NULL,
		username    TEXT NOT NULL,
		password    TEXT NOT NULL,
		profile_pic TEXT NOT NULL DEFAULT ''
	)`,
	`CREATE UNIQUE INDEX IF NOT EXISTS idx_u_credentials_username
		ON u_credentials (username)`,

	// 2. Друзья
	`CREATE TABLE IF NOT EXISTS u_friends (
		id       BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
		uid_from BIGINT NOT NULL REFERENCES u_credentials(id) ON DELETE CASCADE,
		uid_to   BIGINT NOT NULL REFERENCES u_credentials(id) ON DELETE CASCADE,
		CHECK (uid_from <> uid_to),
		UNIQUE (uid_from, uid_to)
	)`,
	`CREATE INDEX IF NOT EXISTS idx_u_friends_uid_to ON u_friends (uid_to)`,

	// 3. Избранное
	`CREATE TABLE IF NOT EXISTS u_favorite (
		id    BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
		uid   BIGINT NOT NULL REFERENCES u_credentials(id) ON DELETE CASCADE,
		artid BIGINT NOT NULL,
		UNIQUE (uid, artid)
	)`,

	// 4. Оценки
	`CREATE TABLE IF NOT EXISTS f_marks (
		id    BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
		artid BIGINT NOT NULL,
		uid   BIGINT NOT NULL REFERENCES u_credentials(id) ON DELETE CASCADE,
		mark SMALLINT NOT NULL CHECK (mark BETWEEN 1 AND 10),
		UNIQUE (uid, artid)
	)`,
	`CREATE INDEX IF NOT EXISTS idx_f_marks_artid ON f_marks (artid)`,

	// 5. Комментарии
	`CREATE TABLE IF NOT EXISTS f_comments (
		id           BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
		uid          BIGINT NOT NULL REFERENCES u_credentials(id) ON DELETE CASCADE,
		artid        BIGINT NOT NULL,
		comment_text VARCHAR(300) NOT NULL
	)`,
	`CREATE INDEX IF NOT EXISTS idx_f_comments_uid_artid ON f_comments (uid, artid)`,
}

func Migrate(ctx context.Context, pool *pgxpool.Pool) error {
	return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		for _, q := range schema {
			if _, err := tx.Exec(ctx, q); err != nil {
				return fmt.Errorf("migrate: %w", err)
			}
		}
		return nil
	})
}
