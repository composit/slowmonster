package cmd //nolint:testpackage // tests need access to unexported helpers

import (
	"strings"
	"testing"
	"time"
)

func TestParseTimeDateTime(t *testing.T) {
	t.Parallel()

	loc := time.FixedZone("test", -5*3600)

	got, err := parseTime("2026-07-30T13:45:10", loc)
	if err != nil {
		t.Fatalf("parseTime() error = %v", err)
	}

	want := time.Date(2026, 7, 30, 13, 45, 10, 0, loc)
	if !got.Equal(want) {
		t.Errorf("parseTime() = %v, want %v", got, want)
	}
}

func TestParseTimeDateOnly(t *testing.T) {
	t.Parallel()

	loc := time.FixedZone("test", -5*3600)

	got, err := parseTime("2026-07-30", loc)
	if err != nil {
		t.Fatalf("parseTime() error = %v", err)
	}

	want := time.Date(2026, 7, 30, 0, 0, 0, 0, loc)
	if !got.Equal(want) {
		t.Errorf("parseTime() = %v, want %v", got, want)
	}
}

func TestParseTimeEmpty(t *testing.T) {
	t.Parallel()

	got, err := parseTime("", time.UTC)
	if err != nil {
		t.Fatalf("parseTime() error = %v", err)
	}

	if !got.IsZero() {
		t.Errorf("parseTime(\"\") = %v, want zero time", got)
	}
}

func TestParseTimeInvalid(t *testing.T) {
	t.Parallel()

	_, err := parseTime("not-a-time", time.UTC)
	if err == nil {
		t.Fatal("parseTime() error = nil, want parse error")
	}

	if !strings.Contains(err.Error(), "failed to parse time") {
		t.Errorf("error %q missing %q", err, "failed to parse time")
	}
}

func TestTimesRangeDefaults(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 8, 3, 12, 0, 0, 0, time.UTC)

	since, until, err := timesRange("", "", now, time.UTC)
	if err != nil {
		t.Fatalf("timesRange() error = %v", err)
	}

	want := time.Date(2026, 7, 27, 12, 0, 0, 0, time.UTC)
	if !since.Equal(want) {
		t.Errorf("since = %v, want %v", since, want)
	}

	if until != nil {
		t.Errorf("until = %v, want nil", until)
	}
}

func TestTimesRangeExplicitBounds(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 8, 3, 12, 0, 0, 0, time.UTC)

	since, until, err := timesRange("2026-08-01", "2026-08-02T18:30:00", now, time.UTC)
	if err != nil {
		t.Fatalf("timesRange() error = %v", err)
	}

	wantSince := time.Date(2026, 8, 1, 0, 0, 0, 0, time.UTC)
	if !since.Equal(wantSince) {
		t.Errorf("since = %v, want %v", since, wantSince)
	}

	wantUntil := time.Date(2026, 8, 2, 18, 30, 0, 0, time.UTC)
	if until == nil || !until.Equal(wantUntil) {
		t.Errorf("until = %v, want %v", until, wantUntil)
	}
}

func TestTimesRangeBadSince(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 8, 3, 12, 0, 0, 0, time.UTC)

	if _, _, err := timesRange("nope", "", now, time.UTC); err == nil || !strings.Contains(err.Error(), "--since") {
		t.Errorf("error = %v, want mention of --since", err)
	}
}

func TestTimesRangeBadUntil(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 8, 3, 12, 0, 0, 0, time.UTC)

	if _, _, err := timesRange("", "nope", now, time.UTC); err == nil || !strings.Contains(err.Error(), "--until") {
		t.Errorf("error = %v, want mention of --until", err)
	}
}

func TestClosedRangeDefaults(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 8, 3, 12, 0, 0, 0, time.UTC)

	since, until, err := closedRange("", "", now, time.UTC)
	if err != nil {
		t.Fatalf("closedRange() error = %v", err)
	}

	want := time.Date(2026, 8, 2, 12, 0, 0, 0, time.UTC)
	if !since.Equal(want) {
		t.Errorf("since = %v, want %v", since, want)
	}

	if until != nil {
		t.Errorf("until = %v, want nil", until)
	}
}

// TestClosedRangeDefaultAcrossDSTBoundary pins the default window to a literal
// 24 hours rather than a calendar day: on a spring-forward date, one day back
// in a DST zone is 23 wall-clock hours, and we want 24.
func TestClosedRangeDefaultAcrossDSTBoundary(t *testing.T) {
	t.Parallel()

	loc, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Skipf("tzdata unavailable: %v", err)
	}

	// 2026-03-08 02:00 EST is the spring-forward transition.
	now := time.Date(2026, 3, 8, 12, 0, 0, 0, loc)

	since, _, err := closedRange("", "", now, loc)
	if err != nil {
		t.Fatalf("closedRange() error = %v", err)
	}

	if got := now.Sub(*since); got != 24*time.Hour {
		t.Errorf("now - since = %v, want 24h", got)
	}
}

func TestClosedRangeExplicitBounds(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 8, 3, 12, 0, 0, 0, time.UTC)

	since, until, err := closedRange("2026-08-01", "2026-08-02T18:30:00", now, time.UTC)
	if err != nil {
		t.Fatalf("closedRange() error = %v", err)
	}

	wantSince := time.Date(2026, 8, 1, 0, 0, 0, 0, time.UTC)
	if !since.Equal(wantSince) {
		t.Errorf("since = %v, want %v", since, wantSince)
	}

	wantUntil := time.Date(2026, 8, 2, 18, 30, 0, 0, time.UTC)
	if until == nil || !until.Equal(wantUntil) {
		t.Errorf("until = %v, want %v", until, wantUntil)
	}
}

func TestClosedRangeBadSince(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 8, 3, 12, 0, 0, 0, time.UTC)

	if _, _, err := closedRange("nope", "", now, time.UTC); err == nil || !strings.Contains(err.Error(), "--since") {
		t.Errorf("error = %v, want mention of --since", err)
	}
}

func TestClosedRangeBadUntil(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 8, 3, 12, 0, 0, 0, time.UTC)

	if _, _, err := closedRange("", "nope", now, time.UTC); err == nil || !strings.Contains(err.Error(), "--until") {
		t.Errorf("error = %v, want mention of --until", err)
	}
}
