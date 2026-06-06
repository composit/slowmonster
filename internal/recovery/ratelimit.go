package recovery

import (
	"sync"
	"time"
)

const (
	limiterWindow    = 15 * time.Minute
	limiterLockout   = 1 * time.Hour
	limiterThreshold = 5
)

// Clock returns the current time. Indirected so tests can simulate
// elapsed time without sleeping.
type Clock func() time.Time

// Limiter is a per-username, in-memory sliding-window failure counter
// with a fixed lockout period. Single-instance only by design; if the
// app is ever scaled out this needs to move to the DB or Redis.
type Limiter struct {
	failures map[string][]time.Time
	now      Clock
	mu       sync.Mutex
}

// NewLimiter returns an empty limiter. Pass time.Now in production.
func NewLimiter(clk Clock) *Limiter {
	if clk == nil {
		clk = time.Now
	}

	return &Limiter{
		failures: make(map[string][]time.Time),
		now:      clk,
	}
}

// Allow reports whether a redemption attempt for the given username may
// proceed. It does NOT record an attempt — call RecordFailure on
// failure or RecordSuccess on success.
func (l *Limiter) Allow(username string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()

	l.gc(username)

	return len(l.failures[username]) < limiterThreshold
}

// RecordFailure logs a failed redemption attempt for the username.
func (l *Limiter) RecordFailure(username string) {
	l.mu.Lock()
	defer l.mu.Unlock()

	l.gc(username)

	l.failures[username] = append(l.failures[username], l.now())
}

// RecordSuccess clears the failure history for the username.
func (l *Limiter) RecordSuccess(username string) {
	l.mu.Lock()
	defer l.mu.Unlock()

	delete(l.failures, username)
}

// gc must be called with the mutex held. It drops failure timestamps
// older than the relevant window. The "relevant window" depends on
// whether the user is currently locked out: while locked out, all
// timestamps within the lockout horizon count; once past lockout, only
// timestamps within the sliding window count.
func (l *Limiter) gc(username string) {
	stamps := l.failures[username]
	if len(stamps) == 0 {
		return
	}

	now := l.now()

	// If the most recent failure plus lockout is still in the future
	// AND the count is at or above threshold, treat as locked out:
	// keep all stamps within (now - lockout).
	mostRecent := stamps[len(stamps)-1]

	cutoff := now.Add(-limiterWindow)

	if len(stamps) >= limiterThreshold && now.Before(mostRecent.Add(limiterLockout)) {
		cutoff = now.Add(-limiterLockout)
	}

	pruned := stamps[:0]

	for _, t := range stamps {
		if t.After(cutoff) {
			pruned = append(pruned, t)
		}
	}

	if len(pruned) == 0 {
		delete(l.failures, username)

		return
	}

	l.failures[username] = pruned
}
