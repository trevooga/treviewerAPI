package service

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"

	"golang.org/x/crypto/bcrypt"

	"cinema-api/internal/repository"
)

const (
	bcryptCost     = 12
	minUsernameKey = 16
)

type UserService struct {
	repo        *repository.Repo
	usernameKey []byte // секрет для HMAC-хеша логина (из .env)
	dummyHash   []byte // для выравнивания времени ответа при несуществующем логине
}

func NewUserService(repo *repository.Repo, usernameKey string) (*UserService, error) {
	if len(usernameKey) < minUsernameKey {
		return nil, fmt.Errorf("username hash key must be at least %d bytes", minUsernameKey)
	}

	dummy, err := bcrypt.GenerateFromPassword([]byte("dummy-password"), bcryptCost)
	if err != nil {
		return nil, fmt.Errorf("generate dummy hash: %w", err)
	}

	return &UserService{
		repo:        repo,
		usernameKey: []byte(usernameKey),
		dummyHash:   dummy,
	}, nil
}

// hashUsername: детерминированный HMAC-SHA256, чтобы по хешу можно было искать пользователя.
// Для паролей он не подходит: там используется bcrypt.
func (s *UserService) hashUsername(username string) string {
	m := hmac.New(sha256.New, s.usernameKey)
	m.Write([]byte(username))
	return hex.EncodeToString(m.Sum(nil))
}

// Register создаёт пользователя и возвращает его id.
// ErrAlreadyExists означает, что такой логин уже занят.
func (s *UserService) Register(ctx context.Context, displayName, username, password string) (int64, error) {
	var err error

	if displayName, err = validateDisplayName(displayName); err != nil {
		return 0, err
	}
	if username, err = validateUsername(username); err != nil {
		return 0, err
	}
	if err = validatePassword(password); err != nil {
		return 0, err
	}

	passwordHash, err := bcrypt.GenerateFromPassword([]byte(password), bcryptCost)
	if err != nil {
		return 0, fmt.Errorf("hash password: %w", err)
	}

	return s.repo.CreateUser(ctx, displayName, s.hashUsername(username), string(passwordHash))
}

// Login проверяет логин и пароль. Токен или сессию выдавайте уровнем выше (хендлер / auth).
// При любой ошибке входа возвращается ErrInvalidCredentials, чтобы не раскрывать, существует ли логин.
func (s *UserService) Login(ctx context.Context, username, password string) (repository.User, error) {
	user, passwordHash, err := s.repo.GetUserForLogin(ctx, s.hashUsername(normalizeUsername(username)))
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			// Тратим то же время, что и при реальной проверке пароля.
			_ = bcrypt.CompareHashAndPassword(s.dummyHash, []byte(password))
			return repository.User{}, ErrInvalidCredentials
		}
		return repository.User{}, err
	}

	if err := bcrypt.CompareHashAndPassword([]byte(passwordHash), []byte(password)); err != nil {
		return repository.User{}, ErrInvalidCredentials
	}
	return user, nil
}

func (s *UserService) GetProfile(ctx context.Context, id int64) (repository.User, error) {
	if err := validateIDs(id); err != nil {
		return repository.User{}, err
	}
	return s.repo.GetUserByID(ctx, id)
}

func (s *UserService) UpdateDisplayName(ctx context.Context, id int64, displayName string) error {
	if err := validateIDs(id); err != nil {
		return err
	}
	displayName, err := validateDisplayName(displayName)
	if err != nil {
		return err
	}
	return s.repo.UpdateDisplayName(ctx, id, displayName)
}

// UpdateProfilePic сохраняет путь до картинки. Сам файл загружайте и проверяйте (тип, размер) отдельно.
func (s *UserService) UpdateProfilePic(ctx context.Context, id int64, path string) error {
	if err := validateIDs(id); err != nil {
		return err
	}
	path, err := validateProfilePic(path)
	if err != nil {
		return err
	}
	return s.repo.UpdateProfilePic(ctx, id, path)
}

func (s *UserService) ChangePassword(ctx context.Context, id int64, oldPassword, newPassword string) error {
	if err := validateIDs(id); err != nil {
		return err
	}
	if err := validatePassword(newPassword); err != nil {
		return err
	}
	if err := s.verifyPassword(ctx, id, oldPassword); err != nil {
		return err
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(newPassword), bcryptCost)
	if err != nil {
		return fmt.Errorf("hash password: %w", err)
	}
	return s.repo.UpdatePassword(ctx, id, string(hash))
}

// DeleteAccount удаляет пользователя после подтверждения паролем.
// Друзья, избранное, оценки и комментарии удаляются каскадом (ON DELETE CASCADE).
func (s *UserService) DeleteAccount(ctx context.Context, id int64, password string) error {
	if err := validateIDs(id); err != nil {
		return err
	}
	if err := s.verifyPassword(ctx, id, password); err != nil {
		return err
	}
	return s.repo.DeleteUser(ctx, id)
}

func (s *UserService) verifyPassword(ctx context.Context, id int64, password string) error {
	hash, err := s.repo.GetPasswordHash(ctx, id)
	if err != nil {
		return err
	}
	if err := bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)); err != nil {
		return ErrInvalidCredentials
	}
	return nil
}
