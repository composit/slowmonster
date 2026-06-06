package devicecodes_test

import (
	"testing"
	"time"

	"git.sr.ht/~mr_mattr/slowmonster/internal/devicecodes"
)

func TestUserCodeLockout_BelowThreshold(t *testing.T) {
	t.Parallel()

	now := time.Unix(1_000_000, 0)
	clk := func() time.Time { return now }
	l := devicecodes.NewUserCodeLockout(clk)

	for i := range 4 {
		if !l.Allow("ABCDEFGH") {
			t.Fatalf("attempt %d should be allowed", i+1)
		}

		l.RecordFailure("ABCDEFGH")
	}

	if !l.Allow("ABCDEFGH") {
		t.Fatal("5th attempt (still below threshold) should be allowed")
	}
}

func TestUserCodeLockout_BlocksAtThreshold(t *testing.T) {
	t.Parallel()

	now := time.Unix(1_000_000, 0)
	clk := func() time.Time { return now }
	l := devicecodes.NewUserCodeLockout(clk)

	for range 5 {
		_ = l.Allow("ABCDEFGH")
		l.RecordFailure("ABCDEFGH")
	}

	if l.Allow("ABCDEFGH") {
		t.Fatal("after 5 failures should be blocked")
	}
}

func TestUserCodeLockout_ClearsAfterLockout(t *testing.T) {
	t.Parallel()

	now := time.Unix(1_000_000, 0)
	cur := now
	clk := func() time.Time { return cur }
	l := devicecodes.NewUserCodeLockout(clk)

	for range 5 {
		_ = l.Allow("ABCDEFGH")
		l.RecordFailure("ABCDEFGH")
	}

	cur = cur.Add(61 * time.Minute)

	if !l.Allow("ABCDEFGH") {
		t.Fatal("after lockout should be allowed")
	}
}

func TestUserCodeLockout_PerCode(t *testing.T) {
	t.Parallel()

	now := time.Unix(1_000_000, 0)
	clk := func() time.Time { return now }
	l := devicecodes.NewUserCodeLockout(clk)

	for range 5 {
		_ = l.Allow("ABCDEFGH")
		l.RecordFailure("ABCDEFGH")
	}

	if !l.Allow("WXYZ1234") {
		t.Fatal("other code should be unaffected")
	}
}
