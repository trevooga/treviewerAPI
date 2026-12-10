package service

import (
	"cinema-api/internal/repository"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"time"
)

type SessionCheckerService struct {
	repo *repository.Repo
}

func NewSessionCheckerService(repo *repository.Repo) *SessionCheckerService {
	return &SessionCheckerService{repo: repo}
}

func (s *SessionCheckerService) NewSession(ctx context.Context, uid int64, token string, expiry time.Time) error {
	if err := s.repo.PutJWT(ctx, uid, hashToken(token), expiry); err != nil {
		return err
	}
	return nil
}

func (s *SessionCheckerService) CheckSession(ctx context.Context, uid int64, token string) (bool, error) {
	if _, err := s.repo.GetJWT(ctx, uid, hashToken(token)); err != nil {
		return false, err
	} else {
		return true, nil
	}
}

func (s *SessionCheckerService) DeleteSession(ctx context.Context, uid int64, token string) error {
	if err := s.repo.DeleteJWT(ctx, uid, hashToken(token)); err != nil {
		return err
	}
	return nil
}

func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}
