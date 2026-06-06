package recovery_test

import (
	"testing"
	"time"

	"git.sr.ht/~mr_mattr/slowmonster/internal/recovery"
)

func TestLimiter_AllowsBelowThreshold(t *testing.T) {
	t.Parallel()

	now := time.Unix(1_000_000, 0)
	clock := func() time.Time { return now }
	l := recovery.NewLimiter(clock)

	for i := range 4 {
		if !l.Allow("alice") {
			t.Fatalf("attempt %d should be allowed", i+1)
		}

		l.RecordFailure("alice")
	}

	if !l.Allow("alice") {
		t.Fatal("5th attempt should still be allowed (threshold is 5 failures)")
	}
}

func TestLimiter_BlocksAtThreshold(t *testing.T) {
	t.Parallel()

	now := time.Unix(1_000_000, 0)
	clock := func() time.Time { return now }
	l := recovery.NewLimiter(clock)

	for i := range 5 {
		if !l.Allow("alice") {
			t.Fatalf("attempt %d should be allowed before lockout", i+1)
		}

		l.RecordFailure("alice")
	}

	if l.Allow("alice") {
		t.Fatal("6th attempt should be blocked after 5 recorded failures")
	}
}

func TestLimiter_ClearsOldFailuresOutsideWindow(t *testing.T) {
	t.Parallel()

	now := time.Unix(1_000_000, 0)
	cur := now
	clock := func() time.Time { return cur }
	l := recovery.NewLimiter(clock)

	for range 5 {
		_ = l.Allow("alice")
		l.RecordFailure("alice")
	}

	if l.Allow("alice") {
		t.Fatal("should be blocked immediately after 5 failures")
	}

	// Advance past the 1-hour lockout.
	cur = cur.Add(61 * time.Minute)

	if !l.Allow("alice") {
		t.Fatal("should be allowed again after lockout expires")
	}
}

func TestLimiter_PerUsername(t *testing.T) {
	t.Parallel()

	now := time.Unix(1_000_000, 0)
	clock := func() time.Time { return now }
	l := recovery.NewLimiter(clock)

	for range 5 {
		_ = l.Allow("alice")
		l.RecordFailure("alice")
	}

	if l.Allow("alice") {
		t.Fatal("alice should be blocked")
	}

	if !l.Allow("bob") {
		t.Fatal("bob should not be affected by alice's failures")
	}
}

func TestLimiter_OldFailuresOutsideSlidingWindowDontCount(t *testing.T) {
	t.Parallel()

	now := time.Unix(1_000_000, 0)
	cur := now
	clock := func() time.Time { return cur }
	l := recovery.NewLimiter(clock)

	// Four failures right now.
	for range 4 {
		_ = l.Allow("alice")
		l.RecordFailure("alice")
	}

	// Skip 16 minutes — those four are now outside the 15-minute window.
	cur = cur.Add(16 * time.Minute)

	for i := range 4 {
		if !l.Allow("alice") {
			t.Fatalf("attempt %d should be allowed (old failures outside window)", i+1)
		}

		l.RecordFailure("alice")
	}
}

func TestLimiter_RecordSuccessClearsState(t *testing.T) {
	t.Parallel()

	now := time.Unix(1_000_000, 0)
	clock := func() time.Time { return now }
	l := recovery.NewLimiter(clock)

	for range 4 {
		_ = l.Allow("alice")
		l.RecordFailure("alice")
	}

	l.RecordSuccess("alice")

	for i := range 5 {
		if !l.Allow("alice") {
			t.Fatalf("attempt %d should be allowed after RecordSuccess cleared state", i+1)
		}

		l.RecordFailure("alice")
	}
}
