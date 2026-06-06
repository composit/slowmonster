package devicecodes_test

import (
	"testing"
	"time"

	"git.sr.ht/~mr_mattr/slowmonster/internal/devicecodes"
)

func TestPollGuard_FirstPollAllowed(t *testing.T) {
	t.Parallel()

	now := time.Unix(1_000_000, 0)
	clk := func() time.Time { return now }
	g := devicecodes.NewPollGuard(5*time.Second, clk)

	ok, _ := g.Allow("hash-a")
	if !ok {
		t.Fatal("first poll should be allowed")
	}
}

func TestPollGuard_SecondPollWithinIntervalDenied(t *testing.T) {
	t.Parallel()

	now := time.Unix(1_000_000, 0)
	clk := func() time.Time { return now }
	g := devicecodes.NewPollGuard(5*time.Second, clk)

	if ok, _ := g.Allow("hash-a"); !ok {
		t.Fatal("first poll should be allowed")
	}

	g.Recorded("hash-a")

	now = now.Add(2 * time.Second)

	ok, retry := g.Allow("hash-a")
	if ok {
		t.Fatal("second poll within interval should be denied")
	}

	if retry < 3*time.Second-time.Millisecond || retry > 3*time.Second {
		t.Fatalf("retry-after = %v, want ~3s", retry)
	}
}

func TestPollGuard_AllowedAfterInterval(t *testing.T) {
	t.Parallel()

	now := time.Unix(1_000_000, 0)
	clk := func() time.Time { return now }
	g := devicecodes.NewPollGuard(5*time.Second, clk)

	_, _ = g.Allow("hash-a")
	g.Recorded("hash-a")

	now = now.Add(6 * time.Second)

	if ok, _ := g.Allow("hash-a"); !ok {
		t.Fatal("poll after interval should be allowed")
	}
}

func TestPollGuard_BumpAddsToInterval(t *testing.T) {
	t.Parallel()

	now := time.Unix(1_000_000, 0)
	clk := func() time.Time { return now }
	g := devicecodes.NewPollGuard(5*time.Second, clk)

	_, _ = g.Allow("hash-a")
	g.Recorded("hash-a")
	g.Bump("hash-a")

	now = now.Add(6 * time.Second)

	ok, retry := g.Allow("hash-a")
	if ok {
		t.Fatalf("after bump, interval should be 10s; retry-after=%v", retry)
	}
}

func TestPollGuard_PerDeviceIsolation(t *testing.T) {
	t.Parallel()

	now := time.Unix(1_000_000, 0)
	clk := func() time.Time { return now }
	g := devicecodes.NewPollGuard(5*time.Second, clk)

	_, _ = g.Allow("hash-a")
	g.Recorded("hash-a")

	if ok, _ := g.Allow("hash-b"); !ok {
		t.Fatal("hash-b should be allowed independently of hash-a")
	}
}
