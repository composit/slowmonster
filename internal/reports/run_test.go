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
