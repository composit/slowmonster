package reports_test

import (
	"errors"
	"math"
	"testing"

	"git.sr.ht/~mr_mattr/slowmonster/internal/reports"
)

func TestParseTimeGoal(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name  string
		input string
		want  float64
	}{
		{"bare integer is hours", "2", 7200},
		{"bare decimal is hours", "1.5", 5400},
		{"zero allowed", "0", 0},
		{"colon form", "1:30", 5400},
		{"colon form sub-hour", "0:45", 2700},
		{"colon form single-digit minutes", "1:05", 3900},
		{"duration minutes", "90m", 5400},
		{"duration hours", "2h", 7200},
		{"duration compound", "1h30m", 5400},
		{"duration decimal", "1.5h", 5400},
		{"duration seconds", "45s", 45},
		{"surrounding whitespace trimmed", " 1:30 ", 5400},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()

			got, err := reports.ParseTimeGoal(c.input)
			if err != nil {
				t.Fatalf("ParseTimeGoal(%q) unexpected error: %v", c.input, err)
			}

			if math.Abs(got-c.want) > 1e-9 {
				t.Errorf("ParseTimeGoal(%q) = %v, want %v", c.input, got, c.want)
			}
		})
	}
}

func TestParseTimeGoalRejects(t *testing.T) {
	t.Parallel()

	for _, input := range []string{
		"", "abc", "-2", "-2h", "-1:30", "1:75", "1:-5", "1:3:0", "1:", ":30", "1h x",
		"inf", "nan", "3e307",
	} {
		t.Run(input, func(t *testing.T) {
			t.Parallel()

			_, err := reports.ParseTimeGoal(input)
			if err == nil {
				t.Fatalf("ParseTimeGoal(%q) expected error, got nil", input)
			}

			if !errors.Is(err, reports.ErrInvalidGoal) {
				t.Errorf("ParseTimeGoal(%q) error = %v, want ErrInvalidGoal", input, err)
			}
		})
	}
}
