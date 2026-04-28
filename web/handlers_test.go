package web

import (
	"math"
	"testing"
)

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
