package version

import (
	"testing"
	"time"
)

// setBuildInfo overrides the package variables for a test and restores them on
// cleanup. Tests using it must NOT call t.Parallel() — the variables are
// package globals.
func setBuildInfo(t *testing.T, v, bt string) {
	t.Helper()

	origV, origBT := Version, BuildTime
	t.Cleanup(func() {
		Version = origV
		BuildTime = origBT
	})

	Version = v
	BuildTime = bt
}

func TestStringWithBuildTime(t *testing.T) {
	setBuildInfo(t, "v1.2.3", "2026-07-29T18:04:11Z")

	want := "v1.2.3 (built 2026-07-29T18:04:11Z)"
	if got := String(); got != want {
		t.Errorf("String() = %q, want %q", got, want)
	}
}

func TestStringWithoutBuildTime(t *testing.T) {
	setBuildInfo(t, "dev", "")

	if got := String(); got != "dev" {
		t.Errorf("String() = %q, want %q", got, "dev")
	}
}

func TestBuildTimeParsed(t *testing.T) {
	setBuildInfo(t, "v1.2.3", "2026-07-29T18:04:11Z")

	got, ok := BuildTimeParsed()
	if !ok {
		t.Fatal("BuildTimeParsed() ok = false, want true")
	}

	want := time.Date(2026, 7, 29, 18, 4, 11, 0, time.UTC)
	if !got.Equal(want) {
		t.Errorf("BuildTimeParsed() = %v, want %v", got, want)
	}
}

func TestBuildTimeParsedEmpty(t *testing.T) {
	setBuildInfo(t, "dev", "")

	if _, ok := BuildTimeParsed(); ok {
		t.Error("BuildTimeParsed() ok = true for empty BuildTime, want false")
	}
}

func TestBuildTimeParsedInvalid(t *testing.T) {
	setBuildInfo(t, "dev", "not-a-time")

	if _, ok := BuildTimeParsed(); ok {
		t.Error("BuildTimeParsed() ok = true for invalid BuildTime, want false")
	}
}
