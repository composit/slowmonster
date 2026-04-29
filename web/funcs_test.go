package web

import (
	"strings"
	"testing"
	"time"
)

func mustLoc(t *testing.T, name string) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation(name)
	if err != nil {
		t.Fatalf("LoadLocation(%q): %v", name, err)
	}
	return loc
}

func TestTimezoneAwareFormatDateTime(t *testing.T) {
	t.Parallel()

	// 2026-04-29 18:00:00 UTC == 2026-04-29 14:00 EDT (NY)
	instant := time.Date(2026, 4, 29, 18, 0, 0, 0, time.UTC)

	tests := []struct {
		name string
		loc  *time.Location
		want string
	}{
		{"UTC formats in UTC", time.UTC, "Apr 29, 2026 6:00 PM"},
		{"NY formats in EDT", mustLoc(t, "America/New_York"), "Apr 29, 2026 2:00 PM"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			funcs := timezoneAwareFuncs(tc.loc)
			fn, ok := funcs["formatDateTime"].(func(*time.Time) string)
			if !ok {
				t.Fatalf("formatDateTime not registered or wrong signature")
			}

			got := fn(&instant)
			if got != tc.want {
				t.Fatalf("formatDateTime = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestTimezoneAwareFormatHandlesNil(t *testing.T) {
	t.Parallel()

	funcs := timezoneAwareFuncs(time.UTC)

	for _, key := range []string{"formatDate", "formatDateTime", "formatDateInput", "formatDateTimeInput"} {
		fn, ok := funcs[key].(func(*time.Time) string)
		if !ok {
			t.Fatalf("%s not registered or wrong signature", key)
		}

		if got := fn(nil); got != "" {
			t.Fatalf("%s(nil) = %q, want empty string", key, got)
		}
	}
}

func TestTimezoneAwareFormatDateInputUsesLocalCalendarDay(t *testing.T) {
	t.Parallel()

	// 2026-04-30 03:00:00 UTC == 2026-04-29 23:00 in NY.
	// formatDateInput must reflect the user's calendar day, not UTC's.
	instant := time.Date(2026, 4, 30, 3, 0, 0, 0, time.UTC)

	funcs := timezoneAwareFuncs(mustLoc(t, "America/New_York"))
	fn, ok := funcs["formatDateInput"].(func(*time.Time) string)
	if !ok {
		t.Fatalf("formatDateInput not registered or wrong signature")
	}

	got := fn(&instant)
	if !strings.HasPrefix(got, "2026-04-29") {
		t.Fatalf("formatDateInput = %q, want prefix 2026-04-29", got)
	}
}
