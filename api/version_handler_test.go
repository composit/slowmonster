package api //nolint:testpackage // matches the package convention of the other handler tests

import (
	"testing"

	"git.sr.ht/~mr_mattr/slowmonster/internal/version"
)

// TestGetVersion mutates the version package globals, so it must not run in
// parallel.
//
//nolint:paralleltest // mutates package globals Version/BuildTime
func TestGetVersion(t *testing.T) {
	origV, origBT := version.Version, version.BuildTime

	t.Cleanup(func() {
		version.Version = origV
		version.BuildTime = origBT
	})

	version.Version = "v1.2.3"
	version.BuildTime = "2026-07-29T18:04:11Z"

	s := &Server{}

	resp, err := s.GetVersion(t.Context(), &GetVersionRequest{})
	if err != nil {
		t.Fatalf("GetVersion() error = %v", err)
	}

	if got := resp.GetVersion(); got != "v1.2.3" {
		t.Errorf("Version = %q, want %q", got, "v1.2.3")
	}

	if got := resp.GetBuildTime(); got != "2026-07-29T18:04:11Z" {
		t.Errorf("BuildTime = %q, want %q", got, "2026-07-29T18:04:11Z")
	}
}
