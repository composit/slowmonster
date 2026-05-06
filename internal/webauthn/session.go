package webauthn

import (
	"crypto/rand"
	"encoding/base64"
	"sync"
	"time"

	"github.com/go-webauthn/webauthn/webauthn"
	"github.com/google/uuid"
)

// Entry is what we stash between begin and finish.
type Entry struct {
	UserID    uuid.UUID
	Name      string                // pending credential name (registration only)
	Data      *webauthn.SessionData // protocol-level state
	expiresAt time.Time
}

// Sessions is a TTL-keyed in-memory store for begin/finish state.
// Single-instance only.
type Sessions struct {
	mu      sync.Mutex
	entries map[string]Entry
	ttl     time.Duration
	stop    chan struct{}
}

// NewSessions returns a store and starts a background sweeper that
// clears expired entries every minute (or twice the TTL, whichever is
// shorter). Call Stop on shutdown.
func NewSessions(ttl time.Duration) *Sessions {
	s := &Sessions{
		entries: make(map[string]Entry),
		ttl:     ttl,
		stop:    make(chan struct{}),
	}

	sweepEvery := time.Minute
	if 2*ttl < sweepEvery {
		sweepEvery = 2 * ttl
	}

	go s.sweep(sweepEvery)

	return s
}

// Stop terminates the background sweeper. Safe to call once.
func (s *Sessions) Stop() {
	close(s.stop)
}

// Put stores e under a fresh random ID and returns the ID.
func (s *Sessions) Put(e Entry) string {
	id := newSessionID()
	e.expiresAt = time.Now().Add(s.ttl)

	s.mu.Lock()
	s.entries[id] = e
	s.mu.Unlock()

	return id
}

// Take atomically retrieves and removes an entry by ID. Returns
// ErrSessionNotFound if absent; ErrSessionExpired if past TTL (and
// removes it).
func (s *Sessions) Take(id string) (Entry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	e, ok := s.entries[id]
	if !ok {
		return Entry{}, ErrSessionNotFound
	}

	delete(s.entries, id)

	if time.Now().After(e.expiresAt) {
		return Entry{}, ErrSessionExpired
	}

	return e, nil
}

func (s *Sessions) sweep(interval time.Duration) {
	t := time.NewTicker(interval)
	defer t.Stop()

	for {
		select {
		case <-s.stop:
			return
		case <-t.C:
			now := time.Now()

			s.mu.Lock()
			for id, e := range s.entries {
				if now.After(e.expiresAt) {
					delete(s.entries, id)
				}
			}
			s.mu.Unlock()
		}
	}
}

func newSessionID() string {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		panic(err)
	}

	return base64.RawURLEncoding.EncodeToString(buf)
}
