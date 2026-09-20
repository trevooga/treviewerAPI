package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrNotFound      = errors.New("not found")
	ErrAlreadyExists = errors.New("already exists")
)

const (
	pgUniqueViolation     = "23505"
	pgForeignKeyViolation = "23503"
)

// mapErr превращает ошибки pgx/Postgres в ошибки репозитория.
func mapErr(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch pgErr.Code {
		case pgUniqueViolation:
			return ErrAlreadyExists
		case pgForeignKeyViolation:
			return ErrNotFound // ссылка на несуществующего пользователя
		}
	}
	return err
}

// ---------- Модели ----------

// User: публичная часть профиля. Хеши логина и пароля сюда не попадают.
type User struct {
	ID          int64  `db:"id"`
	DisplayName string `db:"display_name"`
	ProfilePic  string `db:"profile_pic"`
}

type Mark struct {
	ArtID int64 `db:"artid"`
	Score int16 `db:"score"`
}

type Comment struct {
	ID         int64  `db:"id"`
	UID        int64  `db:"uid"`
	AuthorName string `db:"author_name"`
	Text       string `db:"text"`
}

// ---------- SQL ----------

// users

const qCreateUser = `INSERT INTO u_credentials (display_name, username, password)
	VALUES ($1, $2, $3) RETURNING id`

const qGetUserByID = `SELECT id, display_name, profile_pic FROM u_credentials WHERE id = $1`

const qGetUserForLogin = `SELECT id, display_name, profile_pic, password
	FROM u_credentials WHERE username = $1`

const qGetPasswordHash = `SELECT password FROM u_credentials WHERE id = $1`

const qUpdateDisplayName = `UPDATE u_credentials SET display_name = $1 WHERE id = $2`

const qUpdateProfilePic = `UPDATE u_credentials SET profile_pic = $1 WHERE id = $2`

const qUpdatePassword = `UPDATE u_credentials SET password = $1 WHERE id = $2`

const qDeleteUser = `DELETE FROM u_credentials WHERE id = $1`

// friends

const qAddFriend = `INSERT INTO u_friends (uid_from, uid_to) VALUES ($1, $2)`

const qRemoveFriend = `DELETE FROM u_friends WHERE uid_from = $1 AND uid_to = $2`

const qListFriends = `SELECT c.id, c.display_name, c.profile_pic
	FROM u_friends f
	JOIN u_credentials c ON c.id = f.uid_to
	WHERE f.uid_from = $1
	ORDER BY f.id DESC
	LIMIT $2 OFFSET $3`

// favorites

const qAddFavorite = `INSERT INTO u_favorite (uid, artid) VALUES ($1, $2)
	ON CONFLICT (uid, artid) DO NOTHING`

const qRemoveFavorite = `DELETE FROM u_favorite WHERE uid = $1 AND artid = $2`

const qListFavorites = `SELECT artid FROM u_favorite
	WHERE uid = $1 ORDER BY id DESC LIMIT $2 OFFSET $3`

// marks

const qSetMark = `INSERT INTO f_marks (uid, artid, mark) VALUES ($1, $2, $3)
	ON CONFLICT (uid, artid) DO UPDATE SET mark = EXCLUDED.mark`

const qRemoveMark = `DELETE FROM f_marks WHERE uid = $1 AND artid = $2`

const qListMarks = `SELECT artid, mark AS score FROM f_marks
	WHERE uid = $1 ORDER BY id DESC LIMIT $2 OFFSET $3`

// comments

const qAddComment = `INSERT INTO f_comments (uid, artid, comment_text)
	VALUES ($1, $2, $3) RETURNING id`

const qUpdateComment = `UPDATE f_comments SET comment_text = $1 WHERE id = $2 AND uid = $3`

const qDeleteComment = `DELETE FROM f_comments WHERE id = $1 AND uid = $2`

const qListComments = `SELECT c.id, c.uid, u.display_name AS author_name, c.comment_text AS text
	FROM f_comments c
	JOIN u_credentials u ON u.id = c.uid
	WHERE c.artid = $1
	ORDER BY c.id DESC
	LIMIT $2 OFFSET $3`

// ---------- Repo ----------

type Repo struct {
	pool *pgxpool.Pool
}

func New(pool *pgxpool.Pool) *Repo {
	return &Repo{pool: pool}
}

// execOne выполняет UPDATE/DELETE и возвращает ErrNotFound, если ни одна строка не затронута.
func (r *Repo) execOne(ctx context.Context, op, query string, args ...any) error {
	tag, err := r.pool.Exec(ctx, query, args...)
	if err != nil {
		return fmt.Errorf("%s: %w", op, mapErr(err))
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("%s: %w", op, ErrNotFound)
	}
	return nil
}

// list выполняет SELECT и собирает все строки в срез (пустой срез вместо nil, чтобы JSON давал [] а не null).
func list[T any](ctx context.Context, r *Repo, op string, fn pgx.RowToFunc[T], query string, args ...any) ([]T, error) {
	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", op, err)
	}
	out, err := pgx.CollectRows(rows, fn)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", op, err)
	}
	if out == nil {
		out = []T{}
	}
	return out, nil
}

// ---------- Users ----------

func (r *Repo) CreateUser(ctx context.Context, displayName, usernameHash, passwordHash string) (int64, error) {
	var id int64
	err := r.pool.QueryRow(ctx, qCreateUser, displayName, usernameHash, passwordHash).Scan(&id)
	if err != nil {
		return 0, fmt.Errorf("create user: %w", mapErr(err))
	}
	return id, nil
}

func (r *Repo) GetUserByID(ctx context.Context, id int64) (User, error) {
	var u User
	err := r.pool.QueryRow(ctx, qGetUserByID, id).Scan(&u.ID, &u.DisplayName, &u.ProfilePic)
	if err != nil {
		return User{}, fmt.Errorf("get user by id: %w", mapErr(err))
	}
	return u, nil
}

// GetUserForLogin ищет пользователя по хешу логина и возвращает его профиль и хеш пароля.
func (r *Repo) GetUserForLogin(ctx context.Context, usernameHash string) (User, string, error) {
	var u User
	var passwordHash string
	err := r.pool.QueryRow(ctx, qGetUserForLogin, usernameHash).
		Scan(&u.ID, &u.DisplayName, &u.ProfilePic, &passwordHash)
	if err != nil {
		return User{}, "", fmt.Errorf("get user for login: %w", mapErr(err))
	}
	return u, passwordHash, nil
}

func (r *Repo) GetPasswordHash(ctx context.Context, id int64) (string, error) {
	var hash string
	if err := r.pool.QueryRow(ctx, qGetPasswordHash, id).Scan(&hash); err != nil {
		return "", fmt.Errorf("get password hash: %w", mapErr(err))
	}
	return hash, nil
}

func (r *Repo) UpdateDisplayName(ctx context.Context, id int64, displayName string) error {
	return r.execOne(ctx, "update display name", qUpdateDisplayName, displayName, id)
}

func (r *Repo) UpdateProfilePic(ctx context.Context, id int64, path string) error {
	return r.execOne(ctx, "update profile pic", qUpdateProfilePic, path, id)
}

func (r *Repo) UpdatePassword(ctx context.Context, id int64, passwordHash string) error {
	return r.execOne(ctx, "update password", qUpdatePassword, passwordHash, id)
}

func (r *Repo) DeleteUser(ctx context.Context, id int64) error {
	return r.execOne(ctx, "delete user", qDeleteUser, id)
}

// ---------- Friends ----------

// AddFriend: ErrAlreadyExists, если связь уже есть; ErrNotFound, если пользователя не существует.
func (r *Repo) AddFriend(ctx context.Context, from, to int64) error {
	if _, err := r.pool.Exec(ctx, qAddFriend, from, to); err != nil {
		return fmt.Errorf("add friend: %w", mapErr(err))
	}
	return nil
}

func (r *Repo) RemoveFriend(ctx context.Context, from, to int64) error {
	return r.execOne(ctx, "remove friend", qRemoveFriend, from, to)
}

func (r *Repo) ListFriends(ctx context.Context, uid int64, limit, offset int) ([]User, error) {
	return list(ctx, r, "list friends", pgx.RowToStructByName[User], qListFriends, uid, limit, offset)
}

// ---------- Favorites ----------

// AddFavorite идемпотентен: повторное добавление не даёт ошибку.
func (r *Repo) AddFavorite(ctx context.Context, uid, artid int64) error {
	if _, err := r.pool.Exec(ctx, qAddFavorite, uid, artid); err != nil {
		return fmt.Errorf("add favorite: %w", mapErr(err))
	}
	return nil
}

func (r *Repo) RemoveFavorite(ctx context.Context, uid, artid int64) error {
	return r.execOne(ctx, "remove favorite", qRemoveFavorite, uid, artid)
}

func (r *Repo) ListFavorites(ctx context.Context, uid int64, limit, offset int) ([]int64, error) {
	return list(ctx, r, "list favorites", pgx.RowTo[int64], qListFavorites, uid, limit, offset)
}

// ---------- Marks ----------

// SetMark создаёт оценку или обновляет существующую.
func (r *Repo) SetMark(ctx context.Context, uid, artid int64, score int16) error {
	if _, err := r.pool.Exec(ctx, qSetMark, uid, artid, score); err != nil {
		return fmt.Errorf("set mark: %w", mapErr(err))
	}
	return nil
}

func (r *Repo) RemoveMark(ctx context.Context, uid, artid int64) error {
	return r.execOne(ctx, "remove mark", qRemoveMark, uid, artid)
}

func (r *Repo) ListMarks(ctx context.Context, uid int64, limit, offset int) ([]Mark, error) {
	return list(ctx, r, "list marks", pgx.RowToStructByName[Mark], qListMarks, uid, limit, offset)
}

// ---------- Comments ----------

func (r *Repo) AddComment(ctx context.Context, uid, artid int64, text string) (int64, error) {
	var id int64
	if err := r.pool.QueryRow(ctx, qAddComment, uid, artid, text).Scan(&id); err != nil {
		return 0, fmt.Errorf("add comment: %w", mapErr(err))
	}
	return id, nil
}

// UpdateComment меняет комментарий только если он принадлежит uid.
func (r *Repo) UpdateComment(ctx context.Context, id, uid int64, text string) error {
	return r.execOne(ctx, "update comment", qUpdateComment, text, id, uid)
}

// DeleteComment удаляет комментарий только если он принадлежит uid.
func (r *Repo) DeleteComment(ctx context.Context, id, uid int64) error {
	return r.execOne(ctx, "delete comment", qDeleteComment, id, uid)
}

func (r *Repo) ListComments(ctx context.Context, artid int64, limit, offset int) ([]Comment, error) {
	return list(ctx, r, "list comments", pgx.RowToStructByName[Comment], qListComments, artid, limit, offset)
}
