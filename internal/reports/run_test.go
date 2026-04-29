package reports_test

import (
	"testing"
	"time"

	"git.sr.ht/~mr_mattr/slowmonster/internal/reports"
)

func TestWindowFor(t *testing.T) {
	t.Parallel()

	cases := []struct {
		period   string
		wantDur  time.Duration
		wantDays int
	}{
		{"day", 24 * time.Hour, 1},
		{"week", 7 * 24 * time.Hour, 7},
		{"month", 30 * 24 * time.Hour, 30},
		{"year", 365 * 24 * time.Hour, 365},
	}

	for _, c := range cases {
		t.Run(c.period, func(t *testing.T) {
			t.Parallel()

			gotDur, gotDays := reports.WindowFor(c.period)
			if gotDur != c.wantDur {
				t.Errorf("dur: got %v want %v", gotDur, c.wantDur)
			}

			if gotDays != c.wantDays {
				t.Errorf("days: got %d want %d", gotDays, c.wantDays)
			}
		})
	}
}

func TestWindowForUnknownReturnsZero(t *testing.T) {
	t.Parallel()

	dur, days := reports.WindowFor("decade")
	if dur != 0 || days != 0 {
		t.Errorf("expected zero values, got %v %d", dur, days)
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
