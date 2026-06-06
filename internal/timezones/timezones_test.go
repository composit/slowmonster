package timezones_test

import (
	"testing"
	"time"

	"git.sr.ht/~mr_mattr/slowmonster/internal/timezones"
)

//go:fix inline
func strPtr(s string) *string { return new(s) }

func TestLoad(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		in   *string
		want string
	}{
		{"nil falls back to UTC", nil, "UTC"},
		{"empty string falls back to UTC", new(""), "UTC"},
		{"explicit UTC", new("UTC"), "UTC"},
		{"valid IANA name", new("America/New_York"), "America/New_York"},
		{"unknown name falls back to UTC", new("Mars/Olympus_Mons"), "UTC"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := timezones.Load(tc.in)
			if got == nil {
				t.Fatalf("Load returned nil; want non-nil location")
			}

			if got.String() != tc.want {
				t.Fatalf("Load(%v).String() = %q, want %q", tc.in, got.String(), tc.want)
			}
		})
	}
}

func TestLoadReturnsTimeUTCSentinelForUTC(t *testing.T) {
	t.Parallel()

	got := timezones.Load(new("UTC"))
	if got != time.UTC {
		t.Fatalf("Load(\"UTC\") = %p, want time.UTC (%p)", got, time.UTC)
	}
}

func TestValidate(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		in      string
		wantErr bool
	}{
		{"valid IANA name", "America/New_York", false},
		{"explicit UTC", "UTC", false},
		{"empty rejected", "", true},
		{"unknown rejected", "Mars/Olympus_Mons", true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			err := timezones.Validate(tc.in)
			if (err != nil) != tc.wantErr {
				t.Fatalf("Validate(%q) err = %v, wantErr %v", tc.in, err, tc.wantErr)
			}
		})
	}
}

func TestIANAZonesNonEmpty(t *testing.T) {
	t.Parallel()

	if len(timezones.IANAZones) < 100 {
		t.Fatalf("IANAZones has only %d entries; expected several hundred",
			len(timezones.IANAZones))
	}

	for _, name := range timezones.IANAZones {
		if err := timezones.Validate(name); err != nil {
			t.Fatalf("IANAZones contains invalid entry %q: %v", name, err)
		}
	}
}
