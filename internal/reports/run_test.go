package reports_test

import (
	"testing"
	"time"

	"git.sr.ht/~mr_mattr/slowmonster/internal/reports"
)

func TestWindowFor(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name     string
		weeks    int32
		wantDur  time.Duration
		wantDays int
	}{
		{"one week", 1, 7 * 24 * time.Hour, 7},
		{"two weeks", 2, 14 * 24 * time.Hour, 14},
		{"thirteen weeks", 13, 91 * 24 * time.Hour, 91},
		{"fifty-two weeks", 52, 364 * 24 * time.Hour, 364},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()

			gotDur, gotDays := reports.WindowFor(c.weeks)
			if gotDur != c.wantDur {
				t.Errorf("dur: got %v want %v", gotDur, c.wantDur)
			}

			if gotDays != c.wantDays {
				t.Errorf("days: got %d want %d", gotDays, c.wantDays)
			}
		})
	}
}

func TestWindowForNonPositiveReturnsZero(t *testing.T) {
	t.Parallel()

	for _, w := range []int32{0, -1, -7} {
		dur, days := reports.WindowFor(w)
		if dur != 0 || days != 0 {
			t.Errorf("weeks=%d: expected zero values, got %v %d", w, dur, days)
		}
	}
}

func TestDeriveValue(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name  string
		style string
		days  int
		raw   float64
		want  float64
	}{
		{"total passthrough", "total", 30, 87.5, 87.5},
		{"average div by 7", "average", 7, 14.0, 2.0},
		{"average div by 30", "average", 30, 60.0, 2.0},
		{"average zero raw", "average", 30, 0.0, 0.0},
		{"unknown style passthrough", "median", 7, 5.0, 5.0},
		{"average zero days passthrough", "average", 0, 5.0, 5.0},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()

			got := reports.DeriveValue(c.style, c.days, c.raw)
			if got != c.want {
				t.Errorf("got %v, want %v", got, c.want)
			}
		})
	}
}

func TestStartOfDay(t *testing.T) {
	t.Parallel()

	ny := mustLoadLocation(t, "America/New_York")
	tokyo := mustLoadLocation(t, "Asia/Tokyo")

	cases := []struct {
		now  time.Time
		loc  *time.Location
		want time.Time
		name string
	}{
		{
			name: "utc",
			now:  time.Date(2026, 9, 28, 15, 4, 5, 0, time.UTC),
			loc:  time.UTC,
			want: time.Date(2026, 9, 28, 0, 0, 0, 0, time.UTC),
		},
		{
			// 20:00 UTC is already 05:00 the next day in Tokyo (+09:00).
			name: "positive offset crosses to next local day",
			now:  time.Date(2026, 9, 28, 20, 0, 0, 0, time.UTC),
			loc:  tokyo,
			want: time.Date(2026, 9, 28, 15, 0, 0, 0, time.UTC),
		},
		{
			// 02:00 UTC is still 22:00 the previous day in New York (-04:00 EDT).
			name: "negative offset stays on previous local day",
			now:  time.Date(2026, 9, 28, 2, 0, 0, 0, time.UTC),
			loc:  ny,
			want: time.Date(2026, 9, 27, 4, 0, 0, 0, time.UTC),
		},
		{
			// Spring forward: midnight is still EST (-05:00), noon is EDT.
			name: "dst spring forward",
			now:  time.Date(2026, 3, 8, 16, 0, 0, 0, time.UTC),
			loc:  ny,
			want: time.Date(2026, 3, 8, 5, 0, 0, 0, time.UTC),
		},
		{
			// Fall back: midnight is still EDT (-04:00), noon is EST.
			name: "dst fall back",
			now:  time.Date(2026, 11, 1, 17, 0, 0, 0, time.UTC),
			loc:  ny,
			want: time.Date(2026, 11, 1, 4, 0, 0, 0, time.UTC),
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()

			got := reports.StartOfDay(c.now, c.loc)
			if !got.Equal(c.want) {
				t.Errorf("StartOfDay(%v, %s) = %v, want %v", c.now, c.loc, got.UTC(), c.want)
			}

			if got.Location() != c.loc {
				t.Errorf("location: got %s want %s", got.Location(), c.loc)
			}
		})
	}
}

func mustLoadLocation(t *testing.T, name string) *time.Location {
	t.Helper()

	loc, err := time.LoadLocation(name)
	if err != nil {
		t.Fatalf("loading %s: %v", name, err)
	}

	return loc
}
