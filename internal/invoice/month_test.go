package invoice_test

import (
	"errors"
	"testing"
	"time"

	"git.sr.ht/~mr_mattr/slowmonster/internal/invoice"
)

func TestMonthRangeFebruaryNonLeap(t *testing.T) {
	t.Parallel()

	loc := time.UTC

	start, end, err := invoice.MonthRange(loc, 2025, time.February)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	wantStart := time.Date(2025, time.February, 1, 0, 0, 0, 0, loc)
	wantEnd := time.Date(2025, time.March, 1, 0, 0, 0, 0, loc)

	if !start.Equal(wantStart) {
		t.Errorf("start: got %v want %v", start, wantStart)
	}

	if !end.Equal(wantEnd) {
		t.Errorf("end: got %v want %v", end, wantEnd)
	}
}

func TestMonthRangeDecemberRollsToNextYear(t *testing.T) {
	t.Parallel()

	loc := time.UTC

	start, end, err := invoice.MonthRange(loc, 2025, time.December)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	wantStart := time.Date(2025, time.December, 1, 0, 0, 0, 0, loc)
	wantEnd := time.Date(2026, time.January, 1, 0, 0, 0, 0, loc)

	if !start.Equal(wantStart) {
		t.Errorf("start: got %v want %v", start, wantStart)
	}

	if !end.Equal(wantEnd) {
		t.Errorf("end: got %v want %v", end, wantEnd)
	}
}

func TestMonthRangeUsesProvidedLocation(t *testing.T) {
	t.Parallel()

	loc, err := time.LoadLocation("America/Los_Angeles")
	if err != nil {
		t.Fatalf("loading location: %v", err)
	}

	start, _, err := invoice.MonthRange(loc, 2025, time.March)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if start.Location().String() != "America/Los_Angeles" {
		t.Errorf("location: got %q want America/Los_Angeles", start.Location().String())
	}
}

func TestMonthRangeNilLocationFallsBackToUTC(t *testing.T) {
	t.Parallel()

	start, _, err := invoice.MonthRange(nil, 2025, time.March)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if start.Location() != time.UTC {
		t.Errorf("location: got %v want UTC", start.Location())
	}
}

func TestMonthRangeRejectsBadYear(t *testing.T) {
	t.Parallel()

	cases := []int{1899, 2201, 0, -5}
	for _, y := range cases {
		_, _, err := invoice.MonthRange(time.UTC, y, time.January)
		if !errors.Is(err, invoice.ErrInvalidYear) {
			t.Errorf("year=%d: got %v, want ErrInvalidYear", y, err)
		}
	}
}

func TestMonthRangeRejectsBadMonth(t *testing.T) {
	t.Parallel()

	cases := []time.Month{0, 13, -1}
	for _, m := range cases {
		_, _, err := invoice.MonthRange(time.UTC, 2025, m)
		if !errors.Is(err, invoice.ErrInvalidMonth) {
			t.Errorf("month=%d: got %v, want ErrInvalidMonth", m, err)
		}
	}
}
