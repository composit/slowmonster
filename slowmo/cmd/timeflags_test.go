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
