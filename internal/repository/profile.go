package repository

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// Profile — публичный профиль с настройками и отметками о загруженных картинках.
type Profile struct {
	ID            int64      `db:"id"`
	DisplayName   string     `db:"display_name"`
	MessagePolicy string     `db:"message_policy"`
	FavoriteMovie *int64     `db:"favorite_movie"`
	AvatarAt      *time.Time `db:"avatar_at"`
	BannerAt      *time.Time `db:"banner_at"`
}

// UserBrief — короткая карточка пользователя для списков, поиска и диалогов.
type UserBrief struct {
	ID          int64      `db:"id"`
	DisplayName string     `db:"display_name"`
	AvatarAt    *time.Time `db:"avatar_at"`
}

// KeyBundle — ключи сквозного шифрования. WrappedKey зашифрован ключом из пароля
// пользователя, поэтому сервер не может им воспользоваться.
type KeyBundle struct {
	PublicKey  string `db:"public_key"`
	WrappedKey string `db:"wrapped_key"`
	Salt       string `db:"salt"`
	IV         string `db:"iv"`
	Iterations int    `db:"iterations"`
}

const qGetProfile = `SELECT c.id, c.display_name, c.message_policy, c.favorite_movie,
		(SELECT updated_at FROM u_media WHERE uid = c.id AND kind = 'avatar') AS avatar_at,
		(SELECT updated_at FROM u_media WHERE uid = c.id AND kind = 'banner') AS banner_at
	FROM u_credentials c WHERE c.id = $1`

const qUpdateSettings = `UPDATE u_credentials SET message_policy = $1, favorite_movie = $2 WHERE id = $3`

const qSearchUsers = `SELECT c.id, c.display_name,
		(SELECT updated_at FROM u_media WHERE uid = c.id AND kind = 'avatar') AS avatar_at
	FROM u_credentials c
	WHERE lower(c.display_name) LIKE $1 ESCAPE '\' OR c.username = $2
	ORDER BY (c.username = $2) DESC, lower(c.display_name) = $3 DESC, c.id
	LIMIT $4`

const qGetUserBriefs = `SELECT c.id, c.display_name,
		(SELECT updated_at FROM u_media WHERE uid = c.id AND kind = 'avatar') AS avatar_at
	FROM u_credentials c WHERE c.id = ANY($1)`

const qIsFriend = `SELECT EXISTS (SELECT 1 FROM u_friends WHERE uid_from = $1 AND uid_to = $2)`

const qPutMedia = `INSERT INTO u_media (uid, kind, data, updated_at) VALUES ($1, $2, $3, now())
	ON CONFLICT (uid, kind) DO UPDATE SET data = EXCLUDED.data, updated_at = now()`

const qGetMedia = `SELECT data, updated_at FROM u_media WHERE uid = $1 AND kind = $2`

// maxBannerPaletteBytes — тот же верхний предел, что у bounded-декодера
// постеров. Баннер сверх этого размера не должен попадать в память
// вызывающего кода.
const maxBannerPaletteBytes = 8 << 20

// ErrMediaTooLarge сообщает, что сохранённая картинка превышает безопасный
// размер и не была прочитана.
var ErrMediaTooLarge = errors.New("stored media exceeds the size limit")

// qGetBannerForPalette выбирает ровно ту версию баннера, которую профиль уже
// вернул в banner_at. CASE не отдаёт data, если размер превышает лимит,
// поэтому слишком большие байты не материализуются на клиенте.
const qGetBannerForPalette = `SELECT octet_length(data),
		CASE WHEN octet_length(data) <= $3 THEN data END
	FROM u_media
	WHERE uid = $1 AND kind = 'banner' AND updated_at = $2`

const qDeleteMedia = `DELETE FROM u_media WHERE uid = $1 AND kind = $2`

const qPutKeys = `INSERT INTO u_keys (uid, public_key, wrapped_key, salt, iv, iterations, updated_at)
	VALUES ($1, $2, $3, $4, $5, $6, now())
	ON CONFLICT (uid) DO UPDATE SET public_key = EXCLUDED.public_key, wrapped_key = EXCLUDED.wrapped_key,
		salt = EXCLUDED.salt, iv = EXCLUDED.iv, iterations = EXCLUDED.iterations, updated_at = now()`

const qGetKeys = `SELECT public_key, wrapped_key, salt, iv, iterations FROM u_keys WHERE uid = $1`

const qGetPublicKey = `SELECT public_key FROM u_keys WHERE uid = $1`

func (r *Repo) GetProfile(ctx context.Context, id int64) (Profile, error) {
	rows, err := r.pool.Query(ctx, qGetProfile, id)
	if err != nil {
		return Profile{}, fmt.Errorf("get profile: %w", err)
	}
	p, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[Profile])
	if err != nil {
		return Profile{}, fmt.Errorf("get profile: %w", mapErr(err))
	}
	return p, nil
}

func (r *Repo) UpdateSettings(ctx context.Context, id int64, policy string, favorite *int64) error {
	return r.execOne(ctx, "update settings", qUpdateSettings, policy, favorite, id)
}

// SearchUsers ищет по началу и середине отображаемого имени и по точному хешу логина.
func (r *Repo) SearchUsers(ctx context.Context, pattern, usernameHash, exact string, limit int) ([]UserBrief, error) {
	return list(ctx, r, "search users", pgx.RowToStructByName[UserBrief], qSearchUsers, pattern, usernameHash, exact, limit)
}

func (r *Repo) GetUserBriefs(ctx context.Context, ids []int64) ([]UserBrief, error) {
	return list(ctx, r, "get user briefs", pgx.RowToStructByName[UserBrief], qGetUserBriefs, ids)
}

// IsFriend сообщает, добавил ли from пользователя to в друзья.
func (r *Repo) IsFriend(ctx context.Context, from, to int64) (bool, error) {
	var ok bool
	if err := r.pool.QueryRow(ctx, qIsFriend, from, to).Scan(&ok); err != nil {
		return false, fmt.Errorf("is friend: %w", err)
	}
	return ok, nil
}

func (r *Repo) PutMedia(ctx context.Context, uid int64, kind string, data []byte) error {
	if _, err := r.pool.Exec(ctx, qPutMedia, uid, kind, data); err != nil {
		return fmt.Errorf("put media: %w", mapErr(err))
	}
	return nil
}

func (r *Repo) GetMedia(ctx context.Context, uid int64, kind string) ([]byte, time.Time, error) {
	var data []byte
	var updated time.Time
	if err := r.pool.QueryRow(ctx, qGetMedia, uid, kind).Scan(&data, &updated); err != nil {
		return nil, time.Time{}, fmt.Errorf("get media: %w", mapErr(err))
	}
	return data, updated, nil
}

// GetBannerForPalette читает точную версию сохранённого баннера, которую
// профиль уже выбрал в ответе (владелец + banner_at + kind = 'banner').
// Context применяется и к проверке размера, и к чтению данных; отсутствие
// строки или замена баннера возвращают ErrNotFound, а превышение лимита —
// ErrMediaTooLarge без материализации oversized-байтов.
func (r *Repo) GetBannerForPalette(
	ctx context.Context,
	uid int64,
	updatedAt time.Time,
) ([]byte, error) {
	var size int64
	var data []byte
	err := r.pool.QueryRow(
		ctx,
		qGetBannerForPalette,
		uid,
		updatedAt,
		int64(maxBannerPaletteBytes),
	).Scan(&size, &data)
	if err != nil {
		return nil, fmt.Errorf("get banner for palette: %w", mapErr(err))
	}
	if size > maxBannerPaletteBytes || int64(len(data)) > maxBannerPaletteBytes {
		return nil, fmt.Errorf("get banner for palette: %w", ErrMediaTooLarge)
	}
	// CASE отдаёт data только когда серверный octet_length укладывается в
	// лимит, поэтому длины обязаны совпадать. Расхождение означало бы, что
	// прочитаны не те байты, и такие данные нельзя отдавать декодеру.
	if int64(len(data)) != size {
		return nil, fmt.Errorf(
			"get banner for palette: size mismatch: reported %d, got %d",
			size,
			len(data),
		)
	}
	return data, nil
}

func (r *Repo) DeleteMedia(ctx context.Context, uid int64, kind string) error {
	return r.execOne(ctx, "delete media", qDeleteMedia, uid, kind)
}

func (r *Repo) PutKeys(ctx context.Context, uid int64, k KeyBundle) error {
	if _, err := r.pool.Exec(ctx, qPutKeys, uid, k.PublicKey, k.WrappedKey, k.Salt, k.IV, k.Iterations); err != nil {
		return fmt.Errorf("put keys: %w", mapErr(err))
	}
	return nil
}

func (r *Repo) GetKeys(ctx context.Context, uid int64) (KeyBundle, error) {
	var k KeyBundle
	err := r.pool.QueryRow(ctx, qGetKeys, uid).Scan(&k.PublicKey, &k.WrappedKey, &k.Salt, &k.IV, &k.Iterations)
	if err != nil {
		return KeyBundle{}, fmt.Errorf("get keys: %w", mapErr(err))
	}
	return k, nil
}

func (r *Repo) GetPublicKey(ctx context.Context, uid int64) (string, error) {
	var key string
	if err := r.pool.QueryRow(ctx, qGetPublicKey, uid).Scan(&key); err != nil {
		return "", fmt.Errorf("get public key: %w", mapErr(err))
	}
	return key, nil
}
