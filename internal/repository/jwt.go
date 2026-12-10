package repository

import (
	"context"
	"fmt"
	"time"
)

type JWT struct {
	ID        int64     `db:"id"`
	UID       int64     `db:"uid"`
	Token     string    `db:"token"`
	CreatedAt time.Time `db:"created_at"`
	ExpiresAt time.Time `db:"expires_at"`
}

const qCreateJWT = "INSERT INTO u_jwt (uid, token, expires_at) VALUES ($1, $2, $3) RETURNING id, created_at"

const qGetJWT = "SELECT token FROM u_jwt WHERE uid = $1 AND token = $2"

const qDeleteJWT = "DELETE FROM u_jwt WHERE uid = $1 AND token = $2"

func (r *Repo) PutJWT(ctx context.Context, uid int64, token_hash string, expiresAt time.Time) error {
	_, err := r.pool.Exec(ctx, qCreateJWT, uid, token_hash, expiresAt)
	if err != nil {
		return fmt.Errorf("failed to create JWT %d %w", uid, mapErr(err))
	}
	return nil
}

func (r *Repo) GetJWT(ctx context.Context, uid int64, token_hash string) (*JWT, error) {
	jwt := &JWT{}
	err := r.pool.QueryRow(ctx, qGetJWT, token_hash).Scan(&jwt.Token)
	if err != nil {
		return nil, fmt.Errorf("failed to find token %w", mapErr(err))
	}
	return jwt, nil
}

func (r *Repo) DeleteJWT(ctx context.Context, uid int64, token_hash string) error {
	_, err := r.pool.Exec(ctx, qDeleteJWT, uid, token_hash)
	if err != nil {
		return fmt.Errorf("failed to delete JWT: %w", mapErr(err))
	}
	return nil
}
