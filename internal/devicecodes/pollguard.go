package devicecodes

import (
	"context"
	"sync"
	"time"
)

// slowDownIncrement is added to a key's enforced poll interval on each
// slow_down response, per RFC 8628 §3.5.
const slowDownIncrement = 5 * time.Second

// PollGuard is an in-memory per-device_code poll-rate gate. Single
// instance only by design.
type PollGuard struct {
	now      func() time.Time
	entries  map[string]pollEntry
	baseline time.Duration
	mu       sync.Mutex
}

type pollEntry struct {
	lastPoll time.Time
	extra    time.Duration
}

// NewPollGuard returns a guard with the given baseline interval. Pass
// time.Now in production.
func NewPollGuard(baseline time.Duration, clk func() time.Time) *PollGuard {
	if clk == nil {
		clk = time.Now
	}

	return &PollGuard{
		baseline: baseline,
		now:      clk,
		entries:  make(map[string]pollEntry),
	}
}

// Allow reports whether a poll for the given key may proceed. The
// second return is how long the caller should advise the client to wait
// (zero if ok is true).
func (g *PollGuard) Allow(key string) (bool, time.Duration) {
	g.mu.Lock()
	defer g.mu.Unlock()

	e, ok := g.entries[key]
	if !ok {
		return true, 0
	}

	want := g.baseline + e.extra

	elapsed := g.now().Sub(e.lastPoll)
	if elapsed >= want {
		return true, 0
	}

	return false, want - elapsed
}

// Recorded must be called after a successful Allow when the poll
// actually happened.
func (g *PollGuard) Recorded(key string) {
	g.mu.Lock()
	defer g.mu.Unlock()

	e := g.entries[key]
	e.lastPoll = g.now()
	g.entries[key] = e
}

// Bump adds 5s to the enforced interval for this key. Called after a
// slow_down response so subsequent polls are spaced further.
func (g *PollGuard) Bump(key string) {
	g.mu.Lock()
	defer g.mu.Unlock()

	e := g.entries[key]
	e.extra += slowDownIncrement
	g.entries[key] = e
}

// Forget removes a key's entry. Call this after the device_code reaches
// a terminal state (redeemed, denied, expired).
func (g *PollGuard) Forget(key string) {
	g.mu.Lock()
	defer g.mu.Unlock()

	delete(g.entries, key)
}

// Sweep drops entries that have not been polled in evictAfter. Suitable
// for a 1-minute ticker goroutine.
func (g *PollGuard) Sweep(evictAfter time.Duration) {
	g.mu.Lock()
	defer g.mu.Unlock()

	cutoff := g.now().Add(-evictAfter)
	for k, e := range g.entries {
		if e.lastPoll.Before(cutoff) {
			delete(g.entries, k)
		}
	}
}

// StartSweeper runs Sweep on the given ticker until ctx is canceled.
// Wire this from cmd/server with a context that ends on shutdown.
func (g *PollGuard) StartSweeper(ctx context.Context, every, evictAfter time.Duration) {
	ticker := time.NewTicker(every)

	go func() {
		defer ticker.Stop()

		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				g.Sweep(evictAfter)
			}
		}
	}()
}
