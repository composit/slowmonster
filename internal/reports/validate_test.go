package reports_test

import (
	"errors"
	"testing"

	"git.sr.ht/~mr_mattr/slowmonster/internal/reports"
)

func TestValidateName(t *testing.T) {
	t.Parallel()

	cases := []struct {
		wantErr error
		name    string
		input   string
	}{
		{name: "simple", input: "weekly", wantErr: nil},
		{name: "with hyphens", input: "weekly-review", wantErr: nil},
		{name: "digits ok", input: "q1-2026", wantErr: nil},
		{name: "starts with digit ok", input: "1-foo", wantErr: nil},
		{name: "empty rejected", input: "", wantErr: reports.ErrInvalidName},
		{name: "uppercase rejected", input: "Weekly", wantErr: reports.ErrInvalidName},
		{name: "space rejected", input: "weekly review", wantErr: reports.ErrInvalidName},
		{name: "underscore rejected", input: "weekly_review", wantErr: reports.ErrInvalidName},
		{name: "leading hyphen rejected", input: "-weekly", wantErr: reports.ErrInvalidName},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()

			err := reports.ValidateName(c.input)

			if c.wantErr == nil && err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if c.wantErr != nil && !errors.Is(err, c.wantErr) {
				t.Fatalf("got %v, want errors.Is(%v)", err, c.wantErr)
			}
		})
	}
}

func TestValidateMetric(t *testing.T) {
	t.Parallel()

	for _, ok := range []string{"time", "amount"} {
		if err := reports.ValidateMetric(ok); err != nil {
			t.Errorf("expected %q valid, got %v", ok, err)
		}
	}

	for _, bad := range []string{"", "Time", "amounts", "hours"} {
		if err := reports.ValidateMetric(bad); !errors.Is(err, reports.ErrInvalidMetric) {
			t.Errorf("expected %q rejected, got %v", bad, err)
		}
	}
}

func TestValidateStyle(t *testing.T) {
	t.Parallel()

	for _, ok := range []string{"total", "average"} {
		if err := reports.ValidateStyle(ok); err != nil {
			t.Errorf("expected %q valid, got %v", ok, err)
		}
	}

	for _, bad := range []string{"", "Total", "avg", "mean"} {
		if err := reports.ValidateStyle(bad); !errors.Is(err, reports.ErrInvalidStyle) {
			t.Errorf("expected %q rejected, got %v", bad, err)
		}
	}
}

func TestValidatePeriodWeeks(t *testing.T) {
	t.Parallel()

	for _, ok := range []int32{1, 2, 4, 13, 52} {
		if err := reports.ValidatePeriodWeeks(ok); err != nil {
			t.Errorf("expected %d valid, got %v", ok, err)
		}
	}

	for _, bad := range []int32{0, -1, -52} {
		if err := reports.ValidatePeriodWeeks(bad); !errors.Is(err, reports.ErrInvalidPeriodWeeks) {
			t.Errorf("expected %d rejected, got %v", bad, err)
		}
	}
}
