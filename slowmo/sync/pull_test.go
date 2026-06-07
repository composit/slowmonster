package sync //nolint:testpackage // tests need access to package internals

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"git.sr.ht/~mr_mattr/slowmonster/api"
)

func int64Ptr(i int64) *int64 { return &i }

func TestWriteReportsCreatesFiles(t *testing.T) {
	t.Parallel()

	baseDir := t.TempDir()
	state := &State{Reports: make(map[string]int64)}

	executed := []*api.ExecutedReport{
		{
			Name:        "weekly",
			GeneratedAt: time.Date(2026, 4, 28, 12, 0, 0, 0, time.UTC).UnixNano(),
			Entries: []*api.ExecutedEntry{
				{
					TicketId:          "00000000-0000-0000-0000-000011111111",
					TicketDescription: "Tckt",
					Metric:            "time",
					Style:             "total",
					PeriodWeeks:       1,
					Goal:              1,
					Value:             0.5,
				},
			},
		},
	}

	if err := writeReports(baseDir, executed, state, time.UTC); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	got, err := os.ReadFile(filepath.Join(baseDir, "reports", "weekly.md")) //nolint:gosec // path built from test temp dir
	if err != nil {
		t.Fatalf("expected weekly.md to be written: %v", err)
	}

	if !strings.Contains(string(got), "# weekly") {
		t.Errorf("missing header in:\n%s", got)
	}

	if _, ok := state.Reports["weekly"]; !ok {
		t.Errorf("expected state.Reports to include 'weekly'; got %+v", state.Reports)
	}
}

func TestWriteReportsTrashesRemoved(t *testing.T) {
	t.Parallel()

	baseDir := t.TempDir()

	// Pre-create a stale report file and matching state entry.
	if err := os.MkdirAll(filepath.Join(baseDir, "reports"), 0o700); err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	stalePath := filepath.Join(baseDir, "reports", "stale.md")
	if err := os.WriteFile(stalePath, []byte("# stale\n"), 0o600); err != nil {
		t.Fatalf("write stale: %v", err)
	}

	state := &State{Reports: map[string]int64{"stale": 1}}

	if err := writeReports(baseDir, nil, state, time.UTC); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if _, err := os.Stat(stalePath); !os.IsNotExist(err) {
		t.Errorf("stale.md should have been moved; stat err=%v", err)
	}

	if _, ok := state.Reports["stale"]; ok {
		t.Errorf("expected stale removed from state.Reports; got %+v", state.Reports)
	}

	matches, err := filepath.Glob(filepath.Join(baseDir, "reports", ".trash", "stale_*.md"))
	if err != nil {
		t.Fatalf("glob trashed files: %v", err)
	}

	if len(matches) != 1 {
		t.Errorf("expected 1 trashed file, got %d (%v)", len(matches), matches)
	}
}

func TestWriteReportsRejectsInvalidName(t *testing.T) {
	t.Parallel()

	baseDir := t.TempDir()
	state := &State{Reports: make(map[string]int64)}

	executed := []*api.ExecutedReport{
		{
			Name:        "../escape",
			GeneratedAt: time.Date(2026, 4, 28, 0, 0, 0, 0, time.UTC).UnixNano(),
			Entries:     []*api.ExecutedEntry{{Metric: "time", Style: "total", PeriodWeeks: 1}},
		},
	}

	if err := writeReports(baseDir, executed, state, time.UTC); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// File must NOT exist anywhere outside the reports dir.
	if _, err := os.Stat(filepath.Join(baseDir, "escape.md")); !os.IsNotExist(err) {
		t.Errorf("escape.md should not exist; stat err=%v", err)
	}

	// State must not contain the bad name.
	if _, ok := state.Reports["../escape"]; ok {
		t.Errorf("state.Reports should not contain malformed name; got %+v", state.Reports)
	}
}

func TestWritePrioritiesPage(t *testing.T) {
	t.Parallel()

	baseDir := t.TempDir()
	now := time.Date(2026, 6, 7, 12, 0, 0, 0, time.UTC)

	closedAt := int64(1)
	allTickets := []*api.Ticket{
		{Id: "00000000-0000-0000-0000-0000aaaaaaaa", Description: "Open one", Priority: int64Ptr(1)},
		{Id: "00000000-0000-0000-0000-0000cccccccc", Description: "Closed", ClosedAt: &closedAt},
	}

	if err := writePrioritiesPage(baseDir, allTickets, now); err != nil {
		t.Fatalf("writePrioritiesPage: %v", err)
	}

	got, err := os.ReadFile(PrioritiesPath(baseDir)) //nolint:gosec // path built from test temp dir
	if err != nil {
		t.Fatalf("expected priorities.md to be written: %v", err)
	}

	if !strings.Contains(string(got), "aaaaaaaa: Open one") {
		t.Errorf("expected short-ID line for open ticket; got:\n%s", got)
	}

	if strings.Contains(string(got), "cccccccc") {
		t.Errorf("closed ticket must not appear; got:\n%s", got)
	}
}
