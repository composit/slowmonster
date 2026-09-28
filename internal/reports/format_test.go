package reports_test

import (
	"math"
	"testing"

	"git.sr.ht/~mr_mattr/slowmonster/internal/reports"
)

func TestFormatValue(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name   string
		metric string
		style  string
		want   string
		value  float64
	}{
		{"time total hours+minutes", "time", "total", "1:30", 5400},
		{"time average per day", "time", "average", "0:15/day", 900},
		{"amount total two-decimal", "amount", "total", "12.50", 12.5},
		{"amount average per day", "amount", "average", "1.25/day", 1.25},
		{"unknown metric returns empty", "calories", "total", "", 99},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()

			got := reports.FormatValue(c.metric, c.style, c.value)
			if got != c.want {
				t.Errorf("FormatValue(%q,%q,%v) = %q, want %q", c.metric, c.style, c.value, got, c.want)
			}
		})
	}
}

func TestFormatToday(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name   string
		metric string
		want   string
		value  float64
	}{
		{"time is H:MM without per-day suffix", "time", "1:30", 5400},
		{"amount is two-decimal without per-day suffix", "amount", "12.50", 12.5},
		{"zero time", "time", "0:00", 0},
		{"unknown metric returns empty", "calories", "", 99},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()

			if got := reports.FormatToday(c.metric, c.value); got != c.want {
				t.Errorf("FormatToday(%q,%v) = %q, want %q", c.metric, c.value, got, c.want)
			}
		})
	}
}

func TestFormatGoal(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name   string
		metric string
		want   string
		goal   float64
	}{
		{"time renders hours+minutes", "time", "2:30", 9000},
		{"amount renders two-decimal", "amount", "7.00", 7.0},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()

			got := reports.FormatGoal(c.metric, c.goal)
			if got != c.want {
				t.Errorf("FormatGoal(%q,%v) = %q, want %q", c.metric, c.goal, got, c.want)
			}
		})
	}
}

func TestPercent(t *testing.T) {
	t.Parallel()

	if got := reports.Percent(50, 100); math.Abs(got-50.0) > 1e-9 {
		t.Errorf("Percent(50,100) = %v, want 50", got)
	}

	if got := reports.Percent(7, 0); !math.IsInf(got, 1) {
		t.Errorf("Percent with goal=0 should be +Inf, got %v", got)
	}
}

func TestFormatPercent(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name  string
		want  string
		value float64
		goal  float64
	}{
		{"half", "50.0%", 50, 100},
		{"goal zero returns empty", "", 7, 0},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()

			got := reports.FormatPercent(c.value, c.goal)
			if got != c.want {
				t.Errorf("FormatPercent(%v,%v) = %q, want %q", c.value, c.goal, got, c.want)
			}
		})
	}
}

func TestFormatDelta(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name   string
		metric string
		style  string
		want   string
		value  float64
		goal   float64
	}{
		{"time total positive", "time", "total", "0:30", 9000, 7200},
		{"time total negative", "time", "total", "-1:00", 3600, 7200},
		{"time average per-day", "time", "average", "0:15/day", 1800, 900},
		{"amount total positive", "amount", "total", "2.00", 12.0, 10.0},
		{"amount total negative", "amount", "total", "-5.00", 5.0, 10.0},
		{"amount average per-day", "amount", "average", "0.50/day", 1.5, 1.0},
		{"unknown metric returns empty", "calories", "total", "", 1, 0},
		{"delta zero renders unsigned", "time", "total", "0:00", 7200, 7200},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()

			got := reports.FormatDelta(c.metric, c.style, c.value, c.goal)
			if got != c.want {
				t.Errorf("FormatDelta(%q,%q,%v,%v) = %q, want %q", c.metric, c.style, c.value, c.goal, got, c.want)
			}
		})
	}
}
