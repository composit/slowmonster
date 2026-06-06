package devicecodes

import (
	"sync"
	"time"
)

const (
	userCodeWindow    = 15 * time.Minute
	userCodeLockout   = 1 * time.Hour
	userCodeThreshold = 5
)

// UserCodeLockout is an in-memory per-user_code failed-lookup counter.
// Single instance per process; mirrors recovery.Limiter's shape.
type UserCodeLockout struct {
	failures map[string][]time.Time
	now      func() time.Time
	mu       sync.Mutex
}

// NewUserCodeLockout returns an empty lockout. Pass time.Now in
// production.
func NewUserCodeLockout(clk func() time.Time) *UserCodeLockout {
	if clk == nil {
		clk = time.Now
	}

	return &UserCodeLockout{
		failures: make(map[string][]time.Time),
		now:      clk,
	}
}

// Allow reports whether a /activate lookup for the given user_code may
// proceed. Does not record an attempt.
func (l *UserCodeLockout) Allow(userCode string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()

	l.gc(userCode)

	return len(l.failures[userCode]) < userCodeThreshold
}

// RecordFailure logs a failed lookup for the user_code.
func (l *UserCodeLockout) RecordFailure(userCode string) {
	l.mu.Lock()
	defer l.mu.Unlock()

	l.gc(userCode)

	l.failures[userCode] = append(l.failures[userCode], l.now())
}

// RecordSuccess clears the failure history (e.g., after a successful
// approve/deny so the code's pending lockout is cleared).
func (l *UserCodeLockout) RecordSuccess(userCode string) {
	l.mu.Lock()
	defer l.mu.Unlock()

	delete(l.failures, userCode)
}

func (l *UserCodeLockout) gc(userCode string) {
	stamps := l.failures[userCode]
	if len(stamps) == 0 {
		return
	}

	now := l.now()
	mostRecent := stamps[len(stamps)-1]

	cutoff := now.Add(-userCodeWindow)
	if len(stamps) >= userCodeThreshold && now.Before(mostRecent.Add(userCodeLockout)) {
		cutoff = now.Add(-userCodeLockout)
	}

	pruned := stamps[:0]
	for _, t := range stamps {
		if t.After(cutoff) {
			pruned = append(pruned, t)
		}
	}

	if len(pruned) == 0 {
		delete(l.failures, userCode)

		return
	}

	l.failures[userCode] = pruned
}
