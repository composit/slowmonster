package web

import (
	"math"
	"testing"
	"time"
)

func TestParseFormDateTime(t *testing.T) {
	t.Parallel()

	ny := mustLoc(t, "America/New_York")

	tests := []struct {
		name    string
		in      string
		loc     *time.Location
		wantNil bool
		wantUTC string // expected RFC3339 in UTC; ignored if wantNil
	}{
		{"empty returns nil", "", time.UTC, true, ""},
		{"invalid returns nil", "not-a-date", time.UTC, true, ""},
		{
			name:    "UTC interpretation",
			in:      "2026-04-29T15:00",
			loc:     time.UTC,
			wantUTC: "2026-04-29T15:00:00Z",
		},
		{
			name:    "NY interpretation (EDT, UTC-4)",
			in:      "2026-04-29T15:00",
			loc:     ny,
			wantUTC: "2026-04-29T19:00:00Z",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := parseFormDateTime(tc.in, tc.loc)
			if (got == nil) != tc.wantNil {
				t.Fatalf("parseFormDateTime nil = %v, want %v", got == nil, tc.wantNil)
			}

			if tc.wantNil {
				return
			}

			gotUTC := got.UTC().Format(time.RFC3339)
			if gotUTC != tc.wantUTC {
				t.Fatalf("parseFormDateTime = %s, want %s", gotUTC, tc.wantUTC)
			}
		})
	}
}

func TestParseFormFloat(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		in     string
		want   float64
		wantOK bool
	}{
		{"empty string returns zero ok=false", "", 0, false},
		{"valid integer", "42", 42, true},
		{"valid decimal", "3.14", 3.14, true},
		{"valid negative", "-7.5", -7.5, true},
		{"valid zero", "0", 0, true},
		{"invalid garbage", "abc", 0, false},
		{"invalid mixed", "12abc", 0, false},
		{"infinity rejected", "inf", 0, false},
		{"NaN rejected", "NaN", 0, false},
		{"scientific notation accepted", "1e5", 100000, true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got, ok := parseFormFloat(tc.in)
			if ok != tc.wantOK {
				t.Fatalf("ok = %v, want %v", ok, tc.wantOK)
			}

			if math.Abs(got-tc.want) > 1e-9 {
				t.Fatalf("got = %v, want %v", got, tc.want)
			}
		})
	}
}
