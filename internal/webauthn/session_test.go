package webauthn

import (
	"errors"
	"testing"
	"time"

	"github.com/go-webauthn/webauthn/webauthn"
	"github.com/google/uuid"
)

func TestSessionStorePutGet(t *testing.T) {
	t.Parallel()

	s := NewSessions(time.Minute)
	defer s.Stop()

	uid := uuid.Must(uuid.NewV7())
	data := &webauthn.SessionData{Challenge: "abc"}

	id := s.Put(Entry{UserID: uid, Name: "MacBook", Data: data})

	got, err := s.Take(id)
	if err != nil {
		t.Fatalf("Take: %v", err)
	}

	if got.UserID != uid {
		t.Fatalf("UserID mismatch: got %s want %s", got.UserID, uid)
	}

	if got.Name != "MacBook" {
		t.Fatalf("Name mismatch: got %s", got.Name)
	}

	if got.Data == nil || got.Data.Challenge != "abc" {
		t.Fatalf("data mismatch: %+v", got.Data)
	}
}

func TestSessionStoreTakeIsOneShot(t *testing.T) {
	t.Parallel()

	s := NewSessions(time.Minute)
	defer s.Stop()

	id := s.Put(Entry{Data: &webauthn.SessionData{}})

	if _, err := s.Take(id); err != nil {
		t.Fatalf("first Take should succeed: %v", err)
	}

	_, err := s.Take(id)
	if !errors.Is(err, ErrSessionNotFound) {
		t.Fatalf("second Take should be ErrSessionNotFound, got %v", err)
	}
}

func TestSessionStoreUnknownID(t *testing.T) {
	t.Parallel()

	s := NewSessions(time.Minute)
	defer s.Stop()

	_, err := s.Take("not-a-real-id")
	if !errors.Is(err, ErrSessionNotFound) {
		t.Fatalf("Take unknown ID: got %v want ErrSessionNotFound", err)
	}
}

func TestSessionStoreTTLExpiry(t *testing.T) {
	t.Parallel()

	s := NewSessions(20 * time.Millisecond)
	defer s.Stop()

	id := s.Put(Entry{Data: &webauthn.SessionData{}})

	time.Sleep(50 * time.Millisecond)

	_, err := s.Take(id)
	if !errors.Is(err, ErrSessionExpired) && !errors.Is(err, ErrSessionNotFound) {
		t.Fatalf("expired Take: got %v want ErrSessionExpired or ErrSessionNotFound (after sweep)", err)
	}
}
