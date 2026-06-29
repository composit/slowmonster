package cmd //nolint:testpackage // tests exercise unexported sync gating helpers

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/spf13/cobra"
)

func TestShouldAutoSync(t *testing.T) {
	t.Parallel()

	initializedDir := func(t *testing.T) string {
		t.Helper()

		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, ".state.json"), []byte("{}"), 0o600); err != nil {
			t.Fatalf("writing state file: %v", err)
		}

		return dir
	}

	t.Run("false for non-mutating command even when initialized", func(t *testing.T) {
		t.Parallel()

		got, err := shouldAutoSync(newListCmd(), initializedDir(t))
		if err != nil {
			t.Fatalf("shouldAutoSync() error = %v", err)
		}

		if got {
			t.Errorf("shouldAutoSync() = true, want false for non-mutating command")
		}
	})

	t.Run("false for mutating command when sync dir uninitialized", func(t *testing.T) {
		t.Parallel()

		got, err := shouldAutoSync(withTicketSync(newCreateCmd()), t.TempDir())
		if err != nil {
			t.Fatalf("shouldAutoSync() error = %v", err)
		}

		if got {
			t.Errorf("shouldAutoSync() = true, want false when sync dir uninitialized")
		}
	})

	t.Run("true for mutating command when sync dir initialized", func(t *testing.T) {
		t.Parallel()

		got, err := shouldAutoSync(withTicketSync(newCreateCmd()), initializedDir(t))
		if err != nil {
			t.Fatalf("shouldAutoSync() error = %v", err)
		}

		if !got {
			t.Errorf("shouldAutoSync() = false, want true for mutating command in initialized dir")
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
