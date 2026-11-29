package service

import (
	"context"
	"fmt"

	"cinema-api/internal/realtime"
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

	// 6. Ветки комментариев: ответ хранит id корневого комментария.
	`ALTER TABLE f_comments ADD COLUMN IF NOT EXISTS parent_id BIGINT
		REFERENCES f_comments(id) ON DELETE CASCADE`,
	`ALTER TABLE f_comments ADD COLUMN IF NOT EXISTS created_at TIMESTAMPTZ NOT NULL DEFAULT now()`,
	`CREATE INDEX IF NOT EXISTS idx_f_comments_artid ON f_comments (artid, id)`,

	// 7. Настройки профиля.
	`ALTER TABLE u_credentials ADD COLUMN IF NOT EXISTS message_policy TEXT NOT NULL DEFAULT 'all'`,
	`ALTER TABLE u_credentials ADD COLUMN IF NOT EXISTS favorite_movie BIGINT`,
	`DO $$ BEGIN
		ALTER TABLE u_credentials ADD CONSTRAINT chk_message_policy
			CHECK (message_policy IN ('all', 'friends', 'nobody'));
	EXCEPTION WHEN duplicate_object THEN NULL; END $$`,
	`CREATE INDEX IF NOT EXISTS idx_u_credentials_display_name
		ON u_credentials (lower(display_name) text_pattern_ops)`,

	// 8. Аватар и обложка профиля (уже пережатые сервером JPEG).
	`CREATE TABLE IF NOT EXISTS u_media (
		uid        BIGINT NOT NULL REFERENCES u_credentials(id) ON DELETE CASCADE,
		kind       TEXT NOT NULL CHECK (kind IN ('avatar', 'banner')),
		data       BYTEA NOT NULL,
		updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
		PRIMARY KEY (uid, kind)
	)`,

	// 9. Ключи сквозного шифрования. Сервер хранит только публичный ключ
	// и закрытый ключ, зашифрованный ключом из пароля пользователя.
	`CREATE TABLE IF NOT EXISTS u_keys (
		uid         BIGINT PRIMARY KEY REFERENCES u_credentials(id) ON DELETE CASCADE,
		public_key  TEXT NOT NULL,
		wrapped_key TEXT NOT NULL,
		salt        TEXT NOT NULL,
		iv          TEXT NOT NULL,
		iterations  INT NOT NULL,
		updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
	)`,

	// 10. Расширенные отзывы. Итоговая оценка — среднее семи критериев.
	`CREATE TABLE IF NOT EXISTS f_reviews (
		id          BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
		uid         BIGINT NOT NULL REFERENCES u_credentials(id) ON DELETE CASCADE,
		artid       BIGINT NOT NULL,
		atmosphere  SMALLINT NOT NULL CHECK (atmosphere BETWEEN 1 AND 10),
		sound       SMALLINT NOT NULL CHECK (sound BETWEEN 1 AND 10),
		acting      SMALLINT NOT NULL CHECK (acting BETWEEN 1 AND 10),
		graphics    SMALLINT NOT NULL CHECK (graphics BETWEEN 1 AND 10),
		sets        SMALLINT NOT NULL CHECK (sets BETWEEN 1 AND 10),
		plot        SMALLINT NOT NULL CHECK (plot BETWEEN 1 AND 10),
		complexity  SMALLINT NOT NULL CHECK (complexity BETWEEN 1 AND 10),
		overall     NUMERIC(3,1) GENERATED ALWAYS AS (round(
			(atmosphere + sound + acting + graphics + sets + plot + complexity)::numeric / 7, 1)) STORED,
		recommend   BOOLEAN NOT NULL,
		review_text VARCHAR(2000) NOT NULL DEFAULT '',
		created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
		updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
		UNIQUE (uid, artid)
	)`,
	`CREATE INDEX IF NOT EXISTS idx_f_reviews_artid ON f_reviews (artid)`,

	// 11. Пользовательские теги к фильмам.
	`CREATE TABLE IF NOT EXISTS u_movie_tags (
		uid       BIGINT NOT NULL REFERENCES u_credentials(id) ON DELETE CASCADE,
		artid     BIGINT NOT NULL,
		tag_text  VARCHAR(24) NOT NULL,
		color     CHAR(7) NOT NULL,
		bold      BOOLEAN NOT NULL DEFAULT false,
		glow      BOOLEAN NOT NULL DEFAULT false,
		pixel     BOOLEAN NOT NULL DEFAULT false,
		underline BOOLEAN NOT NULL DEFAULT false,
		updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
		PRIMARY KEY (uid, artid)
	)`,

	// 12. Личные сообщения. Текст зашифрован на клиенте (AES-GCM), сервер видит только шифротекст.
	`CREATE TABLE IF NOT EXISTS m_messages (
		id         BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
		sender     BIGINT NOT NULL REFERENCES u_credentials(id) ON DELETE CASCADE,
		recipient  BIGINT NOT NULL REFERENCES u_credentials(id) ON DELETE CASCADE,
		ciphertext TEXT NOT NULL,
		iv         TEXT NOT NULL,
		created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
		edited_at  TIMESTAMPTZ,
		read_at    TIMESTAMPTZ,
		deleted    BOOLEAN NOT NULL DEFAULT false,
		updated_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
		CHECK (sender <> recipient)
	)`,
	`CREATE INDEX IF NOT EXISTS idx_m_messages_pair
		ON m_messages (LEAST(sender, recipient), GREATEST(sender, recipient), id DESC)`,
	`CREATE INDEX IF NOT EXISTS idx_m_messages_sender_updated ON m_messages (sender, updated_at)`,
	`CREATE INDEX IF NOT EXISTS idx_m_messages_recipient_updated ON m_messages (recipient, updated_at)`,

	// PostgreSQL delivers these notifications only after commit and coalesces
	// repeated notifications for the same participant within a transaction.
	`CREATE OR REPLACE FUNCTION treviewer_notify_account_deleted() RETURNS trigger
		LANGUAGE plpgsql AS $$
		BEGIN
			PERFORM pg_notify('` + realtime.Channel + `', '` + realtime.AccountDeletedPrefix + `' || OLD.id::text);
			RETURN NULL;
		END;
		$$`,
	`CREATE OR REPLACE TRIGGER treviewer_notify_account_deleted
		AFTER DELETE ON u_credentials
		FOR EACH ROW EXECUTE FUNCTION treviewer_notify_account_deleted()`,
	`CREATE OR REPLACE FUNCTION treviewer_notify_messages() RETURNS trigger
		LANGUAGE plpgsql AS $$
		BEGIN
			IF TG_OP = 'DELETE' THEN
				PERFORM pg_notify('` + realtime.Channel + `', OLD.sender::text);
				PERFORM pg_notify('` + realtime.Channel + `', OLD.recipient::text);
			ELSE
				PERFORM pg_notify('` + realtime.Channel + `', NEW.sender::text);
				PERFORM pg_notify('` + realtime.Channel + `', NEW.recipient::text);
			END IF;
			RETURN NULL;
		END;
		$$`,
	`CREATE OR REPLACE TRIGGER treviewer_notify_messages
		AFTER INSERT OR UPDATE OR DELETE ON m_messages
		FOR EACH ROW EXECUTE FUNCTION treviewer_notify_messages()`,
}

func Migrate(ctx context.Context, pool *pgxpool.Pool) error {
	return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		// DDL in concurrent startup transactions can deadlock on lock upgrades.
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('treviewer.schema', 0))`); err != nil {
			return fmt.Errorf("lock schema migration: %w", err)
		}
		for _, q := range schema {
			if _, err := tx.Exec(ctx, q); err != nil {
				return fmt.Errorf("migrate: %w", err)
			}
		}
		return nil
	})
}
