package service

import (
	"context"

	"cinema-api/internal/repository"
)

type SocialService struct {
	repo     *repository.Repo
	antispam *Antispam
}

func NewSocialService(repo *repository.Repo, antispam *Antispam) *SocialService {
	return &SocialService{repo: repo, antispam: antispam}
}

// ---------- Friends ----------
// Связь направленная: uid_from добавил uid_to. Взаимной дружбы здесь нет.

func (s *SocialService) AddFriend(ctx context.Context, from, to int64) error {
	if err := validateIDs(from, to); err != nil {
		return err
	}
	if from == to {
		return invalid("cannot add yourself as a friend")
	}
	return s.repo.AddFriend(ctx, from, to)
}

func (s *SocialService) RemoveFriend(ctx context.Context, from, to int64) error {
	if err := validateIDs(from, to); err != nil {
		return err
	}
	return s.repo.RemoveFriend(ctx, from, to)
}

func (s *SocialService) ListFriends(ctx context.Context, uid int64, limit, offset int) ([]repository.Friend, error) {
	if err := validateIDs(uid); err != nil {
		return nil, err
	}
	limit, offset = normalizePage(limit, offset)
	return s.repo.ListFriends(ctx, uid, limit, offset)
}

// ---------- Favorites ----------

func (s *SocialService) AddFavorite(ctx context.Context, uid, artid int64) error {
	if err := validateIDs(uid, artid); err != nil {
		return err
	}
	return s.repo.AddFavorite(ctx, uid, artid)
}

func (s *SocialService) RemoveFavorite(ctx context.Context, uid, artid int64) error {
	if err := validateIDs(uid, artid); err != nil {
		return err
	}
	return s.repo.RemoveFavorite(ctx, uid, artid)
}

// ListFavorites возвращает id фильмов; данные о них берите из Кинопоиска (с кэшем) в MovieService.
func (s *SocialService) ListFavorites(ctx context.Context, uid int64, limit, offset int) ([]int64, error) {
	if err := validateIDs(uid); err != nil {
		return nil, err
	}
	limit, offset = normalizePage(limit, offset)
	return s.repo.ListFavorites(ctx, uid, limit, offset)
}

// ---------- Marks ----------

// SetMark ставит оценку или меняет существующую.
func (s *SocialService) SetMark(ctx context.Context, uid, artid int64, mark int) error {
	if err := validateIDs(uid, artid); err != nil {
		return err
	}
	if err := validateMark(mark); err != nil {
		return err
	}
	return s.repo.SetMark(ctx, uid, artid, int16(mark))
}

func (s *SocialService) RemoveMark(ctx context.Context, uid, artid int64) error {
	if err := validateIDs(uid, artid); err != nil {
		return err
	}
	return s.repo.RemoveMark(ctx, uid, artid)
}

func (s *SocialService) ListMarks(ctx context.Context, uid int64, limit, offset int) ([]repository.Mark, error) {
	if err := validateIDs(uid); err != nil {
		return nil, err
	}
	limit, offset = normalizePage(limit, offset)
	return s.repo.ListMarks(ctx, uid, limit, offset)
}

// ---------- Comments ----------

// AddComment добавляет комментарий; parentID > 0 — ответ в ветке этого комментария.
func (s *SocialService) AddComment(ctx context.Context, uid, artid int64, text string, parentID int64) (int64, error) {
	if err := validateIDs(uid, artid); err != nil {
		return 0, err
	}
	if parentID < 0 {
		return 0, invalid("parent_id must not be negative")
	}
	text, err := validateComment(text)
	if err != nil {
		return 0, err
	}
	if err := s.antispam.Check(ctx, ActionComment, uid); err != nil {
		return 0, err
	}
	return s.repo.AddThreadComment(ctx, uid, artid, text, parentID)
}

// EditComment: ErrNotFound, если комментария нет или он чужой.
func (s *SocialService) EditComment(ctx context.Context, id, uid int64, text string) error {
	if err := validateIDs(id, uid); err != nil {
		return err
	}
	text, err := validateComment(text)
	if err != nil {
		return err
	}
	if err := s.antispam.Check(ctx, ActionEditMessage, uid); err != nil {
		return err
	}
	return s.repo.UpdateComment(ctx, id, uid, text)
}

// DeleteComment: ErrNotFound, если комментария нет или он чужой.
func (s *SocialService) DeleteComment(ctx context.Context, id, uid int64) error {
	if err := validateIDs(id, uid); err != nil {
		return err
	}
	return s.repo.DeleteComment(ctx, id, uid)
}

func (s *SocialService) ListComments(ctx context.Context, artid int64, limit, offset int) ([]repository.ThreadComment, error) {
	if err := validateIDs(artid); err != nil {
		return nil, err
	}
	limit, offset = normalizePage(limit, offset)
	return s.repo.ListThreadComments(ctx, artid, limit, offset)
}
