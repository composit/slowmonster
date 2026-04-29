package reports_test

import (
	"errors"
	"testing"

	"git.sr.ht/~mr_mattr/slowmonster/internal/reports"
)

func TestValidateName(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		input   string
		wantErr error
	}{
		{"simple", "weekly", nil},
		{"with hyphens", "weekly-review", nil},
		{"digits ok", "q1-2026", nil},
		{"starts with digit ok", "1-foo", nil},
		{"empty rejected", "", reports.ErrInvalidName},
		{"uppercase rejected", "Weekly", reports.ErrInvalidName},
		{"space rejected", "weekly review", reports.ErrInvalidName},
		{"underscore rejected", "weekly_review", reports.ErrInvalidName},
		{"leading hyphen rejected", "-weekly", reports.ErrInvalidName},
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

func TestValidatePeriod(t *testing.T) {
	t.Parallel()

	for _, ok := range []string{"day", "week", "month", "year"} {
		if err := reports.ValidatePeriod(ok); err != nil {
			t.Errorf("expected %q valid, got %v", ok, err)
		}
	}

	for _, bad := range []string{"", "days", "month-to-date", "decade"} {
		if err := reports.ValidatePeriod(bad); !errors.Is(err, reports.ErrInvalidPeriod) {
			t.Errorf("expected %q rejected, got %v", bad, err)
		}
	}
}
