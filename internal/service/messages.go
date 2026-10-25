package service

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"math"
	"sort"
	"time"

	"cinema-api/internal/repository"
)

var (
	// ErrMessagesForbidden — получатель не принимает сообщения от этого пользователя.
	ErrMessagesForbidden = errors.New("recipient does not accept messages")
	// ErrNoKeys — у получателя ещё нет ключа шифрования (он не входил после обновления).
	ErrNoKeys = errors.New("recipient has no encryption keys")
)

const (
	// Сообщение до 2000 символов плюс служебные поля (карточка фильма) после
	// AES-GCM занимает меньше 12 КиБ.
	maxCiphertextBytes = 12 << 10
	ivBytes            = 12
	gcmTagBytes        = 16

	messagePageLimit = 50
	updatesLimit     = 200
)

// MessageService хранит и отдаёт зашифрованные сообщения. Расшифровать их сервер не может:
// ключ диалога выводится на клиентах из их закрытых ключей (ECDH).
type MessageService struct {
	repo     *repository.Repo
	profiles *ProfileService
	antispam *Antispam
}

func NewMessageService(repo *repository.Repo, profiles *ProfileService, antispam *Antispam) *MessageService {
	return &MessageService{repo: repo, profiles: profiles, antispam: antispam}
}

func validateCiphertext(ciphertext, iv string) error {
	ct, err := base64.StdEncoding.DecodeString(ciphertext)
	if err != nil || len(ct) <= gcmTagBytes || len(ct) > maxCiphertextBytes {
		return invalid(fmt.Sprintf("ciphertext must be base64 of %d-%d bytes", gcmTagBytes+1, maxCiphertextBytes))
	}
	nonce, err := base64.StdEncoding.DecodeString(iv)
	if err != nil || len(nonce) != ivBytes {
		return invalid(fmt.Sprintf("iv must be base64 of %d bytes", ivBytes))
	}
	return nil
}

// Send проверяет право писать получателю и лимиты, затем сохраняет шифротекст.
func (s *MessageService) Send(ctx context.Context, sender, recipient int64, ciphertext, iv string) (repository.Message, error) {
	if err := validateIDs(sender, recipient); err != nil {
		return repository.Message{}, err
	}
	if sender == recipient {
		return repository.Message{}, invalid("cannot message yourself")
	}
	if err := validateCiphertext(ciphertext, iv); err != nil {
		return repository.Message{}, err
	}
	if err := s.checkCanSend(ctx, sender, recipient); err != nil {
		return repository.Message{}, err
	}
	if err := s.antispam.Check(ctx, ActionSendMessage, sender); err != nil {
		return repository.Message{}, err
	}

	existing, err := s.repo.HasConversation(ctx, sender, recipient)
	if err != nil {
		return repository.Message{}, err
	}
	if !existing {
		if err := s.antispam.Check(ctx, ActionNewDialog, sender); err != nil {
			return repository.Message{}, err
		}
	}

	return s.repo.AddMessage(ctx, sender, recipient, ciphertext, iv)
}

func (s *MessageService) checkCanSend(ctx context.Context, sender, recipient int64) error {
	view, err := s.profiles.View(ctx, sender, recipient)
	if err != nil {
		return err
	}
	if !view.CanMessage {
		return ErrMessagesForbidden
	}
	if !view.HasKeys {
		return ErrNoKeys
	}
	return nil
}

// Edit заменяет шифротекст своего сообщения.
func (s *MessageService) Edit(ctx context.Context, uid, id int64, ciphertext, iv string) (repository.Message, error) {
	if err := validateIDs(uid, id); err != nil {
		return repository.Message{}, err
	}
	if err := validateCiphertext(ciphertext, iv); err != nil {
		return repository.Message{}, err
	}
	if err := s.antispam.Check(ctx, ActionEditMessage, uid); err != nil {
		return repository.Message{}, err
	}
	return s.repo.EditMessage(ctx, id, uid, ciphertext, iv)
}

// Delete стирает шифротекст своего сообщения; у собеседника оно пропадёт при следующем опросе.
func (s *MessageService) Delete(ctx context.Context, uid, id int64) error {
	if err := validateIDs(uid, id); err != nil {
		return err
	}
	if err := s.antispam.Check(ctx, ActionEditMessage, uid); err != nil {
		return err
	}
	return s.repo.DeleteMessage(ctx, id, uid)
}

// List — страница диалога от новых к старым; before = 0 — с самого нового.
func (s *MessageService) List(ctx context.Context, uid, peer, before int64) ([]repository.Message, error) {
	if err := validateIDs(uid, peer); err != nil {
		return nil, err
	}
	if before <= 0 {
		before = math.MaxInt64
	}
	return s.repo.ListMessages(ctx, uid, peer, before, messagePageLimit)
}

func (s *MessageService) MarkRead(ctx context.Context, uid, peer int64) error {
	if err := validateIDs(uid, peer); err != nil {
		return err
	}
	return s.repo.MarkRead(ctx, uid, peer)
}

// Updates — изменения после since; клиент передаёт updated_at последнего полученного события.
func (s *MessageService) Updates(ctx context.Context, uid int64, since time.Time) ([]repository.Message, error) {
	if err := validateIDs(uid); err != nil {
		return nil, err
	}
	return s.repo.MessageUpdates(ctx, uid, since, updatesLimit)
}

// Conversations — диалоги, свежие сверху.
func (s *MessageService) Conversations(ctx context.Context, uid int64) ([]repository.Conversation, error) {
	if err := validateIDs(uid); err != nil {
		return nil, err
	}
	convs, err := s.repo.ListConversations(ctx, uid)
	if err != nil {
		return nil, err
	}
	sort.Slice(convs, func(i, j int) bool {
		return convs[i].LastMessage.ID > convs[j].LastMessage.ID
	})
	return convs, nil
}
