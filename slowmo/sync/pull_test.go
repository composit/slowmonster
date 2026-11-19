package sync //nolint:testpackage // tests need access to package internals

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"git.sr.ht/~mr_mattr/slowmonster/api"
)

func int64Ptr(i int64) *int64 { return new(i) }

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

	if err := writeReports(t.Context(), baseDir, executed, state, time.UTC); err != nil {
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

	if err := writeReports(t.Context(), baseDir, nil, state, time.UTC); err != nil {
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

	if err := writeReports(t.Context(), baseDir, executed, state, time.UTC); err != nil {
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

//nolint:cyclop,funlen // test function sets up multiple filesystem fixtures; complexity and length are inherent
func TestTrashStaleTicketDirsMovesUnexpectedDirs(t *testing.T) {
	t.Parallel()

	baseDir := t.TempDir()

	// Layout: root ticket aaaaaaaa is expected; its nested child copy
	// aaaaaaaa/bbbbbbbb is stale (the child moved to the root); the
	// root-level bbbbbbbb is the child's expected new location.
	rootDir := filepath.Join(baseDir, "aaaaaaaa")
	staleDir := filepath.Join(rootDir, "bbbbbbbb")
	newDir := filepath.Join(baseDir, "bbbbbbbb")

	for _, dir := range []string{staleDir, newDir} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatalf("mkdir %s: %v", dir, err)
		}

		if err := os.WriteFile(filepath.Join(dir, "ticket.slowmo.yaml"), []byte("slowmo: true\n"), 0o600); err != nil {
			t.Fatalf("write yaml in %s: %v", dir, err)
		}
	}

	if err := os.WriteFile(filepath.Join(rootDir, "ticket.slowmo.yaml"), []byte("slowmo: true\n"), 0o600); err != nil {
		t.Fatalf("write root yaml: %v", err)
	}

	// A directory matching ReportsDir is skipped entirely by the reports-dir
	// branch before the ticket.slowmo.yaml guard is reached.
	reportsDir := filepath.Join(baseDir, "reports")
	if err := os.MkdirAll(reportsDir, 0o700); err != nil {
		t.Fatalf("mkdir reports: %v", err)
	}

	// A directory that is not in expectedDirs and has no ticket.slowmo.yaml
	// must be left alone — this exercises the ticket.slowmo.yaml stat guard.
	scratchDir := filepath.Join(baseDir, "scratch")
	if err := os.MkdirAll(scratchDir, 0o700); err != nil {
		t.Fatalf("mkdir scratch: %v", err)
	}

	expected := map[string]bool{rootDir: true, newDir: true}

	if err := trashStaleTicketDirs(t.Context(), baseDir, expected); err != nil {
		t.Fatalf("trashStaleTicketDirs: %v", err)
	}

	if _, err := os.Stat(staleDir); !os.IsNotExist(err) {
		t.Errorf("stale nested dir should have been moved to trash; stat err=%v", err)
	}

	if _, err := os.Stat(filepath.Join(newDir, "ticket.slowmo.yaml")); err != nil {
		t.Errorf("expected new-location dir to remain: %v", err)
	}

	if _, err := os.Stat(filepath.Join(rootDir, "ticket.slowmo.yaml")); err != nil {
		t.Errorf("expected root ticket dir to remain: %v", err)
	}

	// Covered by the reports-dir skip branch.
	if _, err := os.Stat(reportsDir); err != nil {
		t.Errorf("expected reports dir to remain: %v", err)
	}

	// Covered by the ticket.slowmo.yaml stat guard: lacks the marker file so must be left alone.
	if _, err := os.Stat(scratchDir); err != nil {
		t.Errorf("expected scratch dir to remain (lacks ticket.slowmo.yaml so must be left alone): %v", err)
	}

	matches, err := filepath.Glob(filepath.Join(baseDir, ".trash", "bbbbbbbb_*"))
	if err != nil {
		t.Fatalf("glob trash: %v", err)
	}

	if len(matches) != 1 {
		t.Errorf("expected exactly 1 trashed dir, got %d (%v)", len(matches), matches)
	}
}

func TestPullTrashesMovedTicketOldLocation(t *testing.T) {
	t.Parallel()

	baseDir := t.TempDir()

	parentID := fullIDA
	parent := &api.Ticket{Id: parentID, Description: "Parent"}
	child := &api.Ticket{Id: fullIDB, Description: "Child", ParentId: &parentID}

	c := &mockPushClient{tickets: []*api.Ticket{parent, child}}

	if err := Pull(t.Context(), c, time.UTC, baseDir); err != nil {
		t.Fatalf("first pull: %v", err)
	}

	nestedChildDir := filepath.Join(baseDir, "aaaaaaaa", "bbbbbbbb")
	if _, err := os.Stat(TicketYAMLPath(nestedChildDir)); err != nil {
		t.Fatalf("expected child nested under parent after first pull: %v", err)
	}

	// Close the parent and re-parent the child to the root on the "server".
	closedAt := time.Date(2026, 7, 13, 12, 0, 0, 0, time.UTC).UnixNano()
	parent.ClosedAt = &closedAt
	child.ParentId = nil

	if err := Pull(t.Context(), c, time.UTC, baseDir); err != nil {
		t.Fatalf("second pull: %v", err)
	}

	if _, err := os.Stat(TicketYAMLPath(filepath.Join(baseDir, "bbbbbbbb"))); err != nil {
		t.Errorf("expected child at root after second pull: %v", err)
	}

	if _, err := os.Stat(nestedChildDir); !os.IsNotExist(err) {
		t.Errorf("old nested child copy should have been trashed; stat err=%v", err)
	}

	// The closed parent is still on the server, so its dir must remain mirrored.
	if _, err := os.Stat(TicketYAMLPath(filepath.Join(baseDir, "aaaaaaaa"))); err != nil {
		t.Errorf("closed parent must remain mirrored: %v", err)
	}

	matches, err := filepath.Glob(filepath.Join(baseDir, ".trash", "bbbbbbbb_*"))
	if err != nil {
		t.Fatalf("glob trash: %v", err)
	}

	if len(matches) != 1 {
		t.Errorf("expected old child copy in trash, got %d (%v)", len(matches), matches)
	}
}

func TestTrashStaleTicketDirsErrorsWhenTrashBlocked(t *testing.T) {
	t.Parallel()

	baseDir := t.TempDir()

	// Create a stale ticket directory (not in expectedDirs) with the ticket marker.
	staleDir := filepath.Join(baseDir, "cccccccc")
	if err := os.MkdirAll(staleDir, 0o700); err != nil {
		t.Fatalf("mkdir stale: %v", err)
	}

	if err := os.WriteFile(filepath.Join(staleDir, "ticket.slowmo.yaml"), []byte("slowmo: true\n"), 0o600); err != nil {
		t.Fatalf("write yaml: %v", err)
	}

	// Block .trash creation by placing a regular file at that path.
	trashPath := filepath.Join(baseDir, ".trash")
	if err := os.WriteFile(trashPath, []byte("blocked"), 0o600); err != nil {
		t.Fatalf("write .trash blocker: %v", err)
	}

	err := trashStaleTicketDirs(t.Context(), baseDir, map[string]bool{})
	if err == nil {
		t.Fatal("expected error when trash directory cannot be created, got nil")
	}

	if !strings.Contains(err.Error(), "creating trash directory") {
		t.Errorf("expected error to mention 'creating trash directory'; got: %v", err)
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

	got, err := os.ReadFile(PrioritiesPath(baseDir))
	if err != nil {
		t.Fatalf("expected priorities.md to be written: %v", err)
	}

	if !strings.Contains(string(got), "./aaaaaaaa/ticket.slowmo.yaml: Open one") {
		t.Errorf("expected ticket-path line for open ticket; got:\n%s", got)
	}

	if strings.Contains(string(got), "cccccccc") {
		t.Errorf("closed ticket must not appear; got:\n%s", got)
	}
}

//nolint:funlen // table of filesystem fixtures, one per branch of writeNotesSafely
func TestWriteNotesSafely(t *testing.T) {
	t.Parallel()

	const (
		server   = "server notes\n"
		recorded = "notes from last pull\n"
		edited   = "my unpushed edit\n"
	)

	tests := []struct {
		local        *string // nil = no local notes file
		wantSidecar  *string // nil = sidecar must not exist
		name         string
		recordedHash string
		wantLocal    string
		staleSidecar bool
		wantConflict bool
	}{
		{
			name:         "local missing writes server version",
			recordedHash: hashNotes([]byte(recorded)),
			staleSidecar: true,
			wantLocal:    server,
		},
		{
			name:         "local equals server is left and stale sidecar removed",
			local:        new(server),
			recordedHash: "",
			staleSidecar: true,
			wantLocal:    server,
		},
		{
			name:         "unedited local is overwritten and stale sidecar removed",
			local:        new(recorded),
			recordedHash: hashNotes([]byte(recorded)),
			staleSidecar: true,
			wantLocal:    server,
		},
		{
			name:         "unpushed local edit is kept and server saved to sidecar",
			local:        new(edited),
			recordedHash: hashNotes([]byte(recorded)),
			wantConflict: true,
			wantLocal:    edited,
			wantSidecar:  new(server),
		},
		{
			name:         "unknown recorded hash with differing local is a conflict",
			local:        new(recorded),
			recordedHash: "",
			wantConflict: true,
			wantLocal:    recorded,
			wantSidecar:  new(server),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			dir := t.TempDir()

			if tt.local != nil {
				if err := os.WriteFile(NotesPath(dir), []byte(*tt.local), filePerm); err != nil {
					t.Fatal(err)
				}
			}

			if tt.staleSidecar {
				if err := os.WriteFile(NotesServerPath(dir), []byte("stale\n"), filePerm); err != nil {
					t.Fatal(err)
				}
			}

			conflict, newHash, err := writeNotesSafely(t.Context(), dir, []byte(server), tt.recordedHash)
			if err != nil {
				t.Fatalf("writeNotesSafely: %v", err)
			}

			if conflict != tt.wantConflict {
				t.Errorf("conflict: got %v, want %v", conflict, tt.wantConflict)
			}

			if want := hashNotes([]byte(server)); newHash != want {
				t.Errorf("newHash: got %s, want hash of server notes %s", newHash, want)
			}

			assertFileContent(t, NotesPath(dir), &tt.wantLocal)
			assertFileContent(t, NotesServerPath(dir), tt.wantSidecar)
		})
	}
}

// assertFileContent checks that path holds want, or does not exist when want is nil.
func assertFileContent(t *testing.T, path string, want *string) {
	t.Helper()

	got, err := os.ReadFile(path) //nolint:gosec // path built from test temp dir
	if want == nil {
		if !os.IsNotExist(err) {
			t.Errorf("%s: expected no file; read err=%v content=%q", filepath.Base(path), err, got)
		}

		return
	}

	if err != nil {
		t.Fatalf("reading %s: %v", filepath.Base(path), err)
	}

	if string(got) != *want {
		t.Errorf("%s: got %q, want %q", filepath.Base(path), got, *want)
	}
}

// notesTicket returns ticket aaaaaaaa with the given notes and updated_at.
func notesTicket(notes string, updatedAt int64) *api.Ticket {
	return &api.Ticket{Id: fullIDA, Description: "notes ticket", Notes: notes, UpdatedAt: updatedAt}
}

// TestPullKeepsUnpushedNotesAcrossPulls covers the notes-loss bug: a pull after
// an unpushed local notes edit (and a server-side change) must keep the local
// file, save the server notes to the sidecar, and flag sync_errors — and a
// second pull must not treat the unmerged file as clean.
func TestPullKeepsUnpushedNotesAcrossPulls(t *testing.T) {
	t.Parallel()

	baseDir := t.TempDir()
	c := &mockPushClient{tickets: []*api.Ticket{notesTicket("v1\n", 1)}}

	if err := Pull(t.Context(), c, time.UTC, baseDir); err != nil {
		t.Fatalf("first Pull: %v", err)
	}

	ticketDir := TicketDir(baseDir, "aaaaaaaa")

	const localEdit = "v1\nmy unpushed edit\n"
	if err := os.WriteFile(NotesPath(ticketDir), []byte(localEdit), filePerm); err != nil {
		t.Fatal(err)
	}

	// The ticket changes on the server (e.g. via the web UI).
	c.tickets[0] = notesTicket("v2 from server\n", 2)

	for i := range 2 {
		if err := Pull(t.Context(), c, time.UTC, baseDir); err != nil {
			t.Fatalf("pull %d: %v", i+2, err)
		}

		assertFileContent(t, NotesPath(ticketDir), new(localEdit))
		assertFileContent(t, NotesServerPath(ticketDir), new("v2 from server\n"))
		assertNotesConflictRecorded(t, baseDir, ticketDir, "v2 from server\n", 2)
	}
}

// assertNotesConflictRecorded checks that the ticket YAML carries the notes
// conflict in sync_errors and that state recorded the server's updated_at and
// notes hash.
func assertNotesConflictRecorded(t *testing.T, baseDir, ticketDir, serverNotes string, updatedAt int64) {
	t.Helper()

	yamlData, err := os.ReadFile(TicketYAMLPath(ticketDir))
	if err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(string(yamlData), "sync_errors:") || !strings.Contains(string(yamlData), "notes.slowmo.server.md") {
		t.Errorf("expected notes conflict in sync_errors:\n%s", yamlData)
	}

	state, err := LoadState(baseDir)
	if err != nil {
		t.Fatal(err)
	}

	st := state.Tickets["aaaaaaaa"]
	if st.UpdatedAt != updatedAt || st.NotesHash != hashNotes([]byte(serverNotes)) {
		t.Errorf("state got %+v, want updated_at %d and server notes hash", st, updatedAt)
	}
}
