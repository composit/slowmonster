package sync //nolint:testpackage // tests need access to package internals

import (
	"path/filepath"
	"testing"
)

func TestPrioritiesPaths(t *testing.T) {
	t.Parallel()

	base := "/tmp/data"

	if got, want := PrioritiesPath(base), filepath.Join(base, "priorities.md"); got != want {
		t.Errorf("PrioritiesPath = %q, want %q", got, want)
	}

	if got, want := PrioritiesErrorsPath(base), filepath.Join(base, "priorities.errors.md"); got != want {
		t.Errorf("PrioritiesErrorsPath = %q, want %q", got, want)
	}
}
