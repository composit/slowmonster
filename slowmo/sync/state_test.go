package sync_test

import (
	"os"
	"path/filepath"
	"testing"

	slowmosync "git.sr.ht/~mr_mattr/slowmonster/slowmo/sync"
)

func TestIsInitialized(t *testing.T) {
	t.Parallel()

	t.Run("false when sync dir does not exist", func(t *testing.T) {
		t.Parallel()

		dir := filepath.Join(t.TempDir(), "missing")

		got, err := slowmosync.IsInitialized(dir)
		if err != nil {
			t.Fatalf("IsInitialized() error = %v", err)
		}

		if got {
			t.Errorf("IsInitialized() = true, want false for uninitialized dir")
		}
	})

	t.Run("false when state file absent", func(t *testing.T) {
		t.Parallel()

		dir := t.TempDir()

		got, err := slowmosync.IsInitialized(dir)
		if err != nil {
			t.Fatalf("IsInitialized() error = %v", err)
		}

		if got {
			t.Errorf("IsInitialized() = true, want false when .state.json absent")
		}
	})

	t.Run("true when state file present", func(t *testing.T) {
		t.Parallel()

		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, ".state.json"), []byte("{}"), 0o600); err != nil {
			t.Fatalf("writing state file: %v", err)
		}

		got, err := slowmosync.IsInitialized(dir)
		if err != nil {
			t.Fatalf("IsInitialized() error = %v", err)
		}

		if !got {
			t.Errorf("IsInitialized() = false, want true when .state.json present")
		}
	})
}
