package repository

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// Review — расширенный отзыв: семь критериев 1–10, итог считает БД.
type Review struct {
	ArtID      int64     `db:"artid"`
	Atmosphere int16     `db:"atmosphere"`
	Sound      int16     `db:"sound"`
	Acting     int16     `db:"acting"`
	Graphics   int16     `db:"graphics"`
	Sets       int16     `db:"sets"`
	Plot       int16     `db:"plot"`
	Complexity int16     `db:"complexity"`
	Overall    float64   `db:"overall"`
	Recommend  bool      `db:"recommend"`
	Text       string    `db:"review_text"`
	UpdatedAt  time.Time `db:"updated_at"`
}

// Tag — пользовательская подпись к фильму в профиле.
type Tag struct {
	ArtID     int64  `db:"artid"`
	Text      string `db:"tag_text"`
	Color     string `db:"color"`
	Bold      bool   `db:"bold"`
	Glow      bool   `db:"glow"`
	Pixel     bool   `db:"pixel"`
	Underline bool   `db:"underline"`
}

// ThreadComment — комментарий с указанием корня ветки (0 — корневой).
type ThreadComment struct {
	ID         int64     `db:"id"`
	UID        int64     `db:"uid"`
	AuthorName string    `db:"author_name"`
	Text       string    `db:"text"`
	ParentID   int64     `db:"parent_id"`
	CreatedAt  time.Time `db:"created_at"`
}

const reviewColumns = `artid, atmosphere, sound, acting, graphics, sets, plot, complexity,
	overall::float8 AS overall, recommend, review_text, updated_at`

const qPutReview = `INSERT INTO f_reviews
	(uid, artid, atmosphere, sound, acting, graphics, sets, plot, complexity, recommend, review_text)
	VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
	ON CONFLICT (uid, artid) DO UPDATE SET
		atmosphere = EXCLUDED.atmosphere, sound = EXCLUDED.sound, acting = EXCLUDED.acting,
		graphics = EXCLUDED.graphics, sets = EXCLUDED.sets, plot = EXCLUDED.plot,
		complexity = EXCLUDED.complexity, recommend = EXCLUDED.recommend,
		review_text = EXCLUDED.review_text, updated_at = now()`

const qDeleteReview = `DELETE FROM f_reviews WHERE uid = $1 AND artid = $2`

const qListReviews = `SELECT ` + reviewColumns + ` FROM f_reviews
	WHERE uid = $1 ORDER BY updated_at DESC LIMIT $2 OFFSET $3`

const qGetReview = `SELECT ` + reviewColumns + ` FROM f_reviews WHERE uid = $1 AND artid = $2`

const qPutTag = `INSERT INTO u_movie_tags (uid, artid, tag_text, color, bold, glow, pixel, underline)
	VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
	ON CONFLICT (uid, artid) DO UPDATE SET tag_text = EXCLUDED.tag_text, color = EXCLUDED.color,
		bold = EXCLUDED.bold, glow = EXCLUDED.glow, pixel = EXCLUDED.pixel,
		underline = EXCLUDED.underline, updated_at = now()`

const qDeleteTag = `DELETE FROM u_movie_tags WHERE uid = $1 AND artid = $2`

const qListTags = `SELECT artid, tag_text, color, bold, glow, pixel, underline
	FROM u_movie_tags WHERE uid = $1 ORDER BY updated_at DESC LIMIT $2 OFFSET $3`

const qAddThreadComment = `INSERT INTO f_comments (uid, artid, comment_text, parent_id)
	VALUES ($1, $2, $3, $4) RETURNING id`

// Ответ на ответ привязывается к корню ветки, чтобы ветка была одного уровня.
const qCommentRoot = `SELECT COALESCE(parent_id, id) FROM f_comments WHERE id = $1 AND artid = $2`

const qListThreadComments = `SELECT c.id, c.uid, u.display_name AS author_name, c.comment_text AS text,
		COALESCE(c.parent_id, 0) AS parent_id, c.created_at
	FROM f_comments c
	JOIN u_credentials u ON u.id = c.uid
	WHERE c.artid = $1
	ORDER BY c.id DESC
	LIMIT $2 OFFSET $3`

func (r *Repo) PutReview(ctx context.Context, uid int64, rv Review) error {
	_, err := r.pool.Exec(ctx, qPutReview, uid, rv.ArtID, rv.Atmosphere, rv.Sound, rv.Acting,
		rv.Graphics, rv.Sets, rv.Plot, rv.Complexity, rv.Recommend, rv.Text)
	if err != nil {
		return fmt.Errorf("put review: %w", mapErr(err))
	}
	return nil
}

func (r *Repo) DeleteReview(ctx context.Context, uid, artid int64) error {
	return r.execOne(ctx, "delete review", qDeleteReview, uid, artid)
}

func (r *Repo) ListReviews(ctx context.Context, uid int64, limit, offset int) ([]Review, error) {
	return list(ctx, r, "list reviews", pgx.RowToStructByName[Review], qListReviews, uid, limit, offset)
}

func (r *Repo) GetReview(ctx context.Context, uid, artid int64) (Review, error) {
	rows, err := r.pool.Query(ctx, qGetReview, uid, artid)
	if err != nil {
		return Review{}, fmt.Errorf("get review: %w", err)
	}
	rv, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[Review])
	if err != nil {
		return Review{}, fmt.Errorf("get review: %w", mapErr(err))
	}
	return rv, nil
}

func (r *Repo) PutTag(ctx context.Context, uid int64, t Tag) error {
	_, err := r.pool.Exec(ctx, qPutTag, uid, t.ArtID, t.Text, t.Color, t.Bold, t.Glow, t.Pixel, t.Underline)
	if err != nil {
		return fmt.Errorf("put tag: %w", mapErr(err))
	}
	return nil
}

func (r *Repo) DeleteTag(ctx context.Context, uid, artid int64) error {
	return r.execOne(ctx, "delete tag", qDeleteTag, uid, artid)
}

func (r *Repo) ListTags(ctx context.Context, uid int64, limit, offset int) ([]Tag, error) {
	return list(ctx, r, "list tags", pgx.RowToStructByName[Tag], qListTags, uid, limit, offset)
}

// AddThreadComment добавляет комментарий; parentID = 0 — корневой.
// Если родитель — сам ответ, комментарий попадёт в ветку его корня.
func (r *Repo) AddThreadComment(ctx context.Context, uid, artid int64, text string, parentID int64) (int64, error) {
	var parent *int64
	if parentID > 0 {
		var root int64
		if err := r.pool.QueryRow(ctx, qCommentRoot, parentID, artid).Scan(&root); err != nil {
			return 0, fmt.Errorf("find comment root: %w", mapErr(err))
		}
		parent = &root
	}

	var id int64
	if err := r.pool.QueryRow(ctx, qAddThreadComment, uid, artid, text, parent).Scan(&id); err != nil {
		return 0, fmt.Errorf("add comment: %w", mapErr(err))
	}
	return id, nil
}

func (r *Repo) ListThreadComments(ctx context.Context, artid int64, limit, offset int) ([]ThreadComment, error) {
	return list(ctx, r, "list comments", pgx.RowToStructByName[ThreadComment], qListThreadComments, artid, limit, offset)
}
