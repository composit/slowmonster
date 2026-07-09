package cmd //nolint:testpackage // tests exercise unexported sync gating helpers

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"git.sr.ht/~mr_mattr/slowmonster/slowmo/ui"
)

// recordingUI is a ui.Interactor that captures Displayln output. Only Displayln
// is exercised by pullIfInitialized; the embedded nil interface makes the other
// methods present but unused.
type recordingUI struct {
	ui.Interactor

	lines []string
}

func (r *recordingUI) Displayln(args ...any) {
	r.lines = append(r.lines, strings.TrimRight(fmt.Sprintln(args...), "\n"))
}

// errPullFailed is a static error returned by the fake pull func so tests can
// exercise the warn-on-failure path without a dynamic errors.New (err113).
var errPullFailed = errors.New("pull failed")

// initializedSyncDir returns a temp dir seeded with a .state.json marker so
// slowmosync.IsInitialized reports it as an initialized sync directory.
func initializedSyncDir(t *testing.T) string {
	t.Helper()

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, ".state.json"), []byte("{}"), 0o600); err != nil {
		t.Fatalf("writing state file: %v", err)
	}

	return dir
}

func TestPullIfInitialized(t *testing.T) {
	t.Parallel()

	t.Run("runs pull when sync dir initialized", func(t *testing.T) {
		t.Parallel()

		called := false
		u := &recordingUI{}

		pullIfInitialized(u, initializedSyncDir(t), "post-login sync", func() error {
			called = true

			return nil
		})

		if !called {
			t.Error("pullIfInitialized() did not run pull for an initialized dir")
		}

		if len(u.lines) != 0 {
			t.Errorf("pullIfInitialized() warned unexpectedly: %v", u.lines)
		}
	})

	t.Run("skips pull when sync dir uninitialized", func(t *testing.T) {
		t.Parallel()

		called := false
		u := &recordingUI{}

		pullIfInitialized(u, t.TempDir(), "post-login sync", func() error {
			called = true

			return nil
		})

		if called {
			t.Error("pullIfInitialized() ran pull for an uninitialized dir")
		}
	})

	t.Run("swallows pull error as a warning", func(t *testing.T) {
		t.Parallel()

		u := &recordingUI{}

		pullIfInitialized(u, initializedSyncDir(t), "post-login sync", func() error {
			return errPullFailed
		})

		if len(u.lines) != 1 {
			t.Fatalf("pullIfInitialized() warnings = %v, want exactly one", u.lines)
		}

		if !strings.Contains(u.lines[0], "post-login sync failed") {
			t.Errorf("warning = %q, want it to mention %q", u.lines[0], "post-login sync failed")
		}
	})
}

func TestMutatingCommandsAreAnnotated(t *testing.T) {
	t.Parallel()

	root := NewRootCmd()

	mutating := map[string]bool{
		"create":       true,
		"notes":        true,
		"start":        true,
		"stop":         true,
		"add":          true,
		"edit-times":   true,
		"edit-amounts": true,
		"reorder":      true,
	}

	readOnly := map[string]bool{
		"list":    true,
		"current": true,
		"invoice": true,
		"login":   true,
		"sync":    true,
	}

	for _, c := range root.Commands() {
		name := c.Name()

		annotated := c.Annotations[mutatesTicketsAnnotation] == annotationEnabled

		switch {
		case mutating[name] && !annotated:
			t.Errorf("command %q should be annotated as ticket-mutating", name)
		case readOnly[name] && annotated:
			t.Errorf("command %q should not be annotated as ticket-mutating", name)
		}
	}

	assertReportSubcommands(t, root)
}

// assertReportSubcommands checks that the mutating `report` subcommands are
// annotated while `report list` is not.
func assertReportSubcommands(t *testing.T, root *cobra.Command) {
	t.Helper()

	var report *cobra.Command

	for _, c := range root.Commands() {
		if c.Name() == "report" {
			report = c

			break
		}
	}

	if report == nil {
		t.Fatal("report command not found")
	}

	want := map[string]bool{
		"create": true,
		"list":   false,
		"delete": true,
	}

	for _, c := range report.Commands() {
		annotated := c.Annotations[mutatesTicketsAnnotation] == annotationEnabled
		if w, ok := want[c.Name()]; ok && annotated != w {
			t.Errorf("report %q annotated = %v, want %v", c.Name(), annotated, w)
		}
	}
}
