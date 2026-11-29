package realtime

import (
	"errors"
	"testing"
)

func TestDispatchesOnlyToParticipantsAndCoalesces(t *testing.T) {
	events := NewMessageEvents()
	events.setActive(true)
	first, _, _ := events.Subscribe(1)
	second, _, _ := events.Subscribe(2)
	observer, _, _ := events.Subscribe(3)
	for range 10 {
		events.dispatch("1")
		events.dispatch("2")
		events.dispatch("invalid")
	}
	if len(first.Changes()) != 1 || len(second.Changes()) != 1 || len(observer.Changes()) != 0 {
		t.Fatal("expected one pending event per participant and none for the observer")
	}

	events.dispatch(AccountDeletedPrefix + "1")
	select {
	case <-first.Done():
	default:
		t.Fatal("deleted account's stream is still open")
	}
	select {
	case <-second.Done():
		t.Fatal("deleting one account closed another user's stream")
	default:
	}
}

func TestSubscribeLimitsAndListenerReset(t *testing.T) {
	events := NewMessageEvents()
	if _, _, err := events.Subscribe(1); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("expected ErrUnavailable, got %v", err)
	}
	events.setActive(true)
	var first *Subscription
	var unsubscribe func()
	for i := range maxConnectionsPerUser {
		sub, release, err := events.Subscribe(1)
		if err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			first, unsubscribe = sub, release
		}
	}
	if _, _, err := events.Subscribe(1); !errors.Is(err, ErrConnectionLimit) {
		t.Fatalf("expected per-user limit, got %v", err)
	}
	for i := maxConnectionsPerUser; i < maxConnections; i++ {
		if _, _, err := events.Subscribe(int64(i + 1)); err != nil {
			t.Fatal(err)
		}
	}
	if _, _, err := events.Subscribe(maxConnections + 1); !errors.Is(err, ErrConnectionLimit) {
		t.Fatalf("expected global limit, got %v", err)
	}

	unsubscribe()
	unsubscribe()
	sub, _, err := events.Subscribe(1)
	if err != nil {
		t.Fatal(err)
	}
	events.setActive(false)
	for _, closed := range []*Subscription{first, sub} {
		select {
		case <-closed.Done():
		default:
			t.Fatal("stream slot was released without ending the stream")
		}
	}
	events.setActive(true)
	if events.total != 0 || len(events.users) != 0 {
		t.Fatal("listener reset did not release all quotas")
	}
}
