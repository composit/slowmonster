# Sync Pull Stale-Directory Cleanup Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Make `slowmo sync pull` trash the old on-disk copy of a ticket that was re-parented on the server, instead of leaving a stale duplicate directory behind.

**Architecture:** Pull's cleanup pass (`trashRemovedTickets` in `slowmo/sync/pull.go`) is keyed purely on short IDs present in the server response, so a ticket that *moved* (still on the server, different parent) is never cleaned up at its old path. The fix makes cleanup path-aware: `writeTicketTree` records the set of expected absolute ticket-directory paths for the current pull, and a new `trashStaleTicketDirs` pass walks the data dir and moves any directory containing a `ticket.slowmo.yaml` that is not at an expected path into `.trash/`. The two per-pull tracking maps (short IDs and expected dirs) are bundled into a small `pullSeen` struct to avoid growing `writeTicketTree`'s parameter list.

**Tech Stack:** Go, stdlib only (`os`, `path/filepath`, `log/slog`). Tests use the existing `package sync` internal-test style with `t.TempDir()` and the existing `mockPushClient` from `push_test.go`.

**Repo context for the implementer:**

- Work in the worktree `/home/matt/repos/slowmonster/trees/fix-sync-pull-stale-dirs` on branch `fix-sync-pull-stale-dirs`. All paths below are relative to that root.
- Run tests with `go test ./slowmo/sync/...` (or `just test ./slowmo/sync/...`, which adds `-race`).
- Repo commit style is conventional commits with a scope, e.g. `fix(slowmo/sync): ...`.
- The `sync` package predates the repo's context-threading convention: `Pull` and every helper in `pull.go` take no `context.Context`, and there is no ctx available at the call sites being modified. New helpers deliberately follow the existing package style; do NOT add a `ctx` parameter only to this one new function.
- Why the closed parent's own directory must remain: `GetTickets` returns closed tickets too (no `closed_at` filter), and pull is a full mirror. Only *deleted* tickets — and now *stale copies of moved tickets* — go to `.trash/`.

---

### Task 1: `trashStaleTicketDirs` — path-aware stale-directory trashing

**Files:**
- Modify: `slowmo/sync/pull.go` (add one function, no signature changes yet)
- Test: `slowmo/sync/pull_test.go` (add one test)

- [ ] **Step 1: Write the failing test**

Append to `slowmo/sync/pull_test.go`:

```go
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

	// A non-ticket directory (no ticket.slowmo.yaml) must be left alone.
	plainDir := filepath.Join(baseDir, "reports")
	if err := os.MkdirAll(plainDir, 0o700); err != nil {
		t.Fatalf("mkdir reports: %v", err)
	}

	expected := map[string]bool{rootDir: true, newDir: true}

	if err := trashStaleTicketDirs(baseDir, expected); err != nil {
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

	if _, err := os.Stat(plainDir); err != nil {
		t.Errorf("expected non-ticket dir to remain: %v", err)
	}

	matches, err := filepath.Glob(filepath.Join(baseDir, ".trash", "bbbbbbbb_*"))
	if err != nil {
		t.Fatalf("glob trash: %v", err)
	}

	if len(matches) != 1 {
		t.Errorf("expected exactly 1 trashed dir, got %d (%v)", len(matches), matches)
	}
}
```

- [ ] **Step 2: Run the test to verify it fails**

Run: `go test ./slowmo/sync/ -run TestTrashStaleTicketDirs -v`
Expected: FAIL to build with `undefined: trashStaleTicketDirs`

- [ ] **Step 3: Implement `trashStaleTicketDirs`**

Add to `slowmo/sync/pull.go`, directly after `trashRemovedTickets`:

```go
// trashStaleTicketDirs moves ticket directories that are not at their
// expected location for this pull into .trash. This catches tickets that
// were re-parented on the server: writeTicketTree writes them at their new
// path, but the copy at the old path would otherwise linger forever, since
// trashRemovedTickets only handles tickets absent from the server entirely.
func trashStaleTicketDirs(baseDir string, expectedDirs map[string]bool) error {
	trashBase := TrashDir(baseDir)

	walkErr := filepath.WalkDir(baseDir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return nil //nolint:nilerr // skip unreadable entries and keep searching
		}

		if !d.IsDir() || path == baseDir {
			return nil
		}

		if d.Name() == ".trash" || path == ReportsDir(baseDir) {
			return filepath.SkipDir
		}

		if expectedDirs[path] {
			return nil
		}

		// Only trash directories that are actually ticket directories.
		if _, statErr := os.Stat(TicketYAMLPath(path)); statErr != nil {
			return nil
		}

		if mkErr := os.MkdirAll(trashBase, dirPerm); mkErr != nil {
			return fmt.Errorf("creating trash directory: %w", mkErr)
		}

		trashDest := filepath.Join(trashBase, fmt.Sprintf("%s_%d", d.Name(), time.Now().UnixNano()))

		if renameErr := os.Rename(path, trashDest); renameErr != nil {
			slog.Warn("failed to move stale ticket directory to trash", "path", path, "error", renameErr)

			return nil
		}

		slog.Info("moved stale ticket directory to trash", "path", path)

		// The directory no longer exists at this path; don't descend.
		return filepath.SkipDir
	})
	if walkErr != nil {
		return fmt.Errorf("walking sync tree for stale directories: %w", walkErr)
	}

	return nil
}
```

Notes for the implementer:
- All imports used (`fmt`, `log/slog`, `os`, `path/filepath`, `time`) are already imported by `pull.go`.
- An expected directory can never be nested inside a stale one (every ancestor of an expected ticket dir is itself written by `writeTicketTree`), so `filepath.SkipDir` after trashing is safe.

- [ ] **Step 4: Run the test to verify it passes**

Run: `go test ./slowmo/sync/ -run TestTrashStaleTicketDirs -v`
Expected: PASS

Then run the whole package: `go test ./slowmo/sync/...`
Expected: ok

- [ ] **Step 5: Commit**

```bash
git add slowmo/sync/pull.go slowmo/sync/pull_test.go
git commit -m "feat(slowmo/sync): add path-aware stale ticket dir trashing"
```

---

### Task 2: Wire expected-dir tracking through Pull

**Files:**
- Modify: `slowmo/sync/pull.go` (`Pull`, `writeAllTrees`, `writeTicketTree`, `finalizePull`; add `pullSeen` struct)
- Modify: `slowmo/sync/push_test.go` (add `ReportClient` stubs to `mockPushClient` so it satisfies `PullClient`)
- Test: `slowmo/sync/pull_test.go` (add end-to-end regression test for the reported bug)

- [ ] **Step 1: Make `mockPushClient` satisfy `PullClient`**

`PullClient` is `client.TicketClient + client.TimeClient + client.AmountClient + client.ReportClient`. The mock already implements the first three. Append the `ReportClient` methods to the mock-method block in `slowmo/sync/push_test.go` (after the `GetAmounts`/`DeleteAmount` lines, around line 63):

```go
func (m *mockPushClient) CreateReport(string, []*api.ReportEntry) (*api.Report, error) {
	return nil, nil //nolint:nilnil // mock: no report and no error is the point
}
func (m *mockPushClient) ListReports() ([]*api.Report, error)          { return nil, nil }
func (m *mockPushClient) DeleteReport(string) error                    { return nil }
func (m *mockPushClient) RunReports() ([]*api.ExecutedReport, error)   { return nil, nil }
```

- [ ] **Step 2: Write the failing regression test**

Append to `slowmo/sync/pull_test.go`. This reproduces the reported bug end-to-end: close a top-level ticket, re-parent its child to the root, pull again, and require the old nested copy to be trashed while the closed parent's own directory remains mirrored.

```go
func TestPullTrashesMovedTicketOldLocation(t *testing.T) {
	t.Parallel()

	baseDir := t.TempDir()

	parentID := fullIDA
	parent := &api.Ticket{Id: parentID, Description: "Parent"}
	child := &api.Ticket{Id: fullIDB, Description: "Child", ParentId: &parentID}

	c := &mockPushClient{tickets: []*api.Ticket{parent, child}}

	if err := Pull(c, time.UTC, baseDir); err != nil {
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

	if err := Pull(c, time.UTC, baseDir); err != nil {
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
```

Note: `fullIDA`/`fullIDB` are existing constants in `push_test.go` (`00000000-0000-0000-0000-0000aaaaaaaa` / `...bbbbbbbb`); same package, so the test can use them directly.

- [ ] **Step 3: Run the test to verify it fails**

Run: `go test ./slowmo/sync/ -run TestPullTrashesMovedTicketOldLocation -v`
Expected: FAIL on the `old nested child copy should have been trashed` assertion (and the trash-glob count). The first-pull assertions and the root-level child assertion must already pass — if they don't, stop and re-read the diff before proceeding.

- [ ] **Step 4: Thread expected-dir tracking through pull**

All changes in `slowmo/sync/pull.go`.

Add the struct (near the top of the file, after the `PullClient` interface):

```go
// pullSeen tracks, for a single pull, which short IDs the server returned
// and the absolute directory each ticket was written to. Both feed the
// post-write cleanup: shortIDs drives trashing of deleted tickets,
// dirs drives trashing of stale copies of moved tickets.
type pullSeen struct {
	shortIDs map[string]bool
	dirs     map[string]bool
}
```

In `Pull`, replace:

```go
	// Track which short IDs are present in the server response.
	serverShortIDs := make(map[string]bool, len(allTickets))

	if writeErr := writeAllTrees(baseDir, rootTickets, childrenByParent, timesByTicket, amountsByTicket, state, serverShortIDs, loc); writeErr != nil {
		return writeErr
	}
```

with:

```go
	seen := &pullSeen{
		shortIDs: make(map[string]bool, len(allTickets)),
		dirs:     make(map[string]bool, len(allTickets)),
	}

	if writeErr := writeAllTrees(baseDir, rootTickets, childrenByParent, timesByTicket, amountsByTicket, state, seen, loc); writeErr != nil {
		return writeErr
	}
```

and the final line of `Pull`:

```go
	return finalizePull(c, baseDir, state, seen, loc, len(allTickets))
```

Change `writeAllTrees` to take `seen *pullSeen` instead of `serverShortIDs map[string]bool` and pass it through:

```go
func writeAllTrees(
	baseDir string,
	rootTickets []*api.Ticket,
	childrenByParent map[string][]*api.Ticket,
	timesByTicket map[string][]*api.Time,
	amountsByTicket map[string][]*api.Amount,
	state *State,
	seen *pullSeen,
	loc *time.Location,
) error {
	for _, t := range rootTickets {
		if err := writeTicketTree(baseDir, nil, t, childrenByParent, timesByTicket, amountsByTicket, state, seen, loc); err != nil {
			return err
		}
	}

	return nil
}
```

Change `writeTicketTree` the same way — parameter `serverShortIDs map[string]bool` becomes `seen *pullSeen`, and the top of the function records both facts:

```go
	shortID := ShortID(t.GetId())
	seen.shortIDs[shortID] = true

	ticketDir := filepath.Join(parentDir, shortID)
	seen.dirs[ticketDir] = true
```

(the recursive call at the bottom passes `seen` through unchanged).

Change `finalizePull` to take `seen *pullSeen` instead of `serverShortIDs map[string]bool`, and run the new cleanup right after the existing one:

```go
func finalizePull(c PullClient, baseDir string, state *State, seen *pullSeen, loc *time.Location, ticketCount int) error {
	if err := trashRemovedTickets(baseDir, state, seen.shortIDs); err != nil {
		return fmt.Errorf("cleaning up removed tickets: %w", err)
	}

	if err := trashStaleTicketDirs(baseDir, seen.dirs); err != nil {
		return fmt.Errorf("cleaning up moved tickets: %w", err)
	}
	...
```

(the rest of `finalizePull` is unchanged). `trashRemovedTickets` itself keeps its `map[string]bool` parameter — call it with `seen.shortIDs`.

- [ ] **Step 5: Run the test to verify it passes**

Run: `go test ./slowmo/sync/ -run TestPullTrashesMovedTicketOldLocation -v`
Expected: PASS

Then the whole package with race: `go test -race ./slowmo/sync/...`
Expected: ok

- [ ] **Step 6: Commit**

```bash
git add slowmo/sync/pull.go slowmo/sync/pull_test.go slowmo/sync/push_test.go
git commit -m "fix(slowmo/sync): trash stale ticket dirs left behind by re-parenting"
```

---

### Task 3: Full-repo verification

**Files:** none new — verification only, plus any mechanical fixes it demands.

- [ ] **Step 1: Format**

Run: `just format`
Expected: no diff, or only mechanical formatting changes to the files touched in Tasks 1–2. If it produced changes, re-run the package tests.

- [ ] **Step 2: Lint everything**

Run: `just lint`
Expected: clean. This runs golangci-lint and nilaway over the whole repo. Fix any findings in the code added by Tasks 1–2 (do not "fix" pre-existing findings in untouched code — report them instead).

- [ ] **Step 3: Full test suite**

Run: `just test`
Expected: all packages ok (this is `go test -race ./...`; integration tests are build-tag-gated and will not run).

- [ ] **Step 4: Commit (only if Steps 1–2 changed files)**

```bash
git add -u
git commit -m "chore(slowmo/sync): format and lint fixes for stale-dir cleanup"
```
