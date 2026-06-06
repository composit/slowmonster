package mcpserver_test

import (
	"testing"
	"time"

	"git.sr.ht/~mr_mattr/slowmonster/internal/mcpserver"
)

func TestParseRFC3339(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		in      string
		wantNS  int64
		wantErr bool
	}{
		{"utc_zulu", "2026-06-03T08:00:00Z", time.Date(2026, 6, 3, 8, 0, 0, 0, time.UTC).UnixNano(), false},
		{"with_offset", "2026-06-03T08:00:00-04:00", time.Date(2026, 6, 3, 12, 0, 0, 0, time.UTC).UnixNano(), false},
		{"with_nanos", "2026-06-03T08:00:00.123456789Z", time.Date(2026, 6, 3, 8, 0, 0, 123456789, time.UTC).UnixNano(), false},
		{"empty", "", 0, true},
		{"garbage", "not-a-time", 0, true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got, err := mcpserver.ParseRFC3339(tc.in)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error, got %d", got)
				}

				return
			}

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if got != tc.wantNS {
				t.Fatalf("got %d, want %d", got, tc.wantNS)
			}
		})
	}
}

func TestFormatUnixNano(t *testing.T) {
	t.Parallel()

	ns := time.Date(2026, 6, 3, 8, 0, 0, 0, time.UTC).UnixNano()

	got := mcpserver.FormatUnixNano(ns)
	if got != "2026-06-03T08:00:00Z" {
		t.Fatalf("got %q want %q", got, "2026-06-03T08:00:00Z")
	}

	if mcpserver.FormatUnixNano(0) != "" {
		t.Fatalf("zero should map to empty string")
	}
}
