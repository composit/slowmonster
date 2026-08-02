# Priorities Refresh On Push Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Regenerate `priorities.md` at the end of every successful `ticket.slowmo.yaml` push so priority edits made in yaml files show up on the page without a full pull.

**Architecture:** `refreshAfterPush` in `slowmo/sync/push.go` already refetches the full ticket list (`refreshed`) from the server after a push. We add a best-effort call to the existing `writePrioritiesPage` helper (`slowmo/sync/pull.go:115`) with that list — zero extra API calls, one file write. A write failure is logged with `slog.WarnContext` and never fails the push, mirroring the existing `tryRefreshParentFile` pattern.

**Tech Stack:** Go, existing `slowmo/sync` package internals (`writePrioritiesPage`, `PrioritiesPath`), stdlib testing with the package's `mockPushClient`.

**Spec:** `docs/superpowers/specs/2026-08-02-priorities-refresh-on-push-design.md`

**Worktree:** `trees/priorities-refresh-on-push` (branch `priorities-refresh-on-push`). All commands below run from the worktree root.

**Repo conventions that will bite you:**
- Tests in this package use `//nolint:testpackage` (they need package internals) — add tests to the existing `slowmo/sync/push_test.go`, do not create a new `_test` package.
- The `paralleltest` linter requires `t.Parallel()` as the first statement of every test; `wsl` requires blank lines between logical blocks (match the style of the existing tests in `push_test.go` exactly).
- `go test` must be run with `-race` — use the `just test` recipe, which does this.
- Lint before every commit: `go tool golangci-lint run ./slowmo/sync/...`.

---

### Task 1: Regenerate priorities.md after a successful yaml push

**Files:**
- Modify: `slowmo/sync/push.go` (add helper near `tryRefreshParentFile` ~line 311; add call at the end of `refreshAfterPush` ~line 300)
- Test: `slowmo/sync/push_test.go` (append)

- [ ] **Step 1: Write the failing test**

Append to `slowmo/sync/push_test.go`. It pushes a root ticket whose yaml sets `priority: 2` and asserts the priorities page at the base dir was (re)generated from the refreshed server state. The existing `mockPushClient.UpdateTicket` already replaces the stored ticket, so the post-push `GetTickets` returns the ticket with priority 2.

```go
func TestPushTicketRefreshesPrioritiesPage(t *testing.T) {
	t.Parallel()

	baseDir := t.TempDir()

	rootID := "019632ab-0000-7000-8000-00000000000a"
	rootShort := ShortID(rootID) // "0000000a"
	rootDir := TicketDir(baseDir, rootShort)

	if err := os.MkdirAll(rootDir, dirPerm); err != nil {
		t.Fatal(err)
	}

	root := &api.Ticket{Id: rootID, Description: "root"}
	c := &mockPushClient{tickets: []*api.Ticket{root}}

	// The pushed yaml assigns priority 2; the refreshed server state must be
	// reflected in a regenerated priorities page.
	rootYAML := "slowmo: true\ndescription: root\npriority: 2\nnotes: ./notes.slowmo.md\nchild_tickets: []\n"
	if err := os.WriteFile(TicketYAMLPath(rootDir), []byte(rootYAML), filePerm); err != nil {
		t.Fatal(err)
	}

	state := &State{Tickets: map[string]TicketState{
		rootShort: {FullID: rootID},
	}}
	if err := state.Save(baseDir); err != nil {
		t.Fatal(err)
	}

	if err := Push(t.Context(), c, TicketYAMLPath(rootDir), time.UTC, baseDir); err != nil {
		t.Fatalf("Push returned error: %v", err)
	}

	got, readErr := os.ReadFile(PrioritiesPath(baseDir))
	if readErr != nil {
		t.Fatalf("priorities page not regenerated after push: %v", readErr)
	}

	page := string(got)
	if !strings.Contains(page, "# Priority 2") {
		t.Errorf("page missing '# Priority 2' section:\n%s", page)
	}

	wantLine := "./" + rootShort + "/ticket.slowmo.yaml: root"
	if !strings.Contains(page, wantLine) {
		t.Errorf("page missing entry %q:\n%s", wantLine, page)
	}
}
```

All imports used (`os`, `strings`, `time`, `api`) are already imported by `push_test.go`.

- [ ] **Step 2: Run the test to verify it fails**

Run: `just test -run TestPushTicketRefreshesPrioritiesPage ./slowmo/sync/...`
Expected: FAIL with `priorities page not regenerated after push: open .../priorities.md: no such file or directory`

- [ ] **Step 3: Implement the minimal code**

In `slowmo/sync/push.go`, add immediately after the `tryRefreshParentFile` function (before `refreshParentFile`):

```go
// tryWritePrioritiesPage regenerates the priorities page from the freshly
// fetched ticket list. Best-effort: a stale page is only the pre-existing
// behavior, so a write failure never fails a push that already succeeded
// server-side.
func tryWritePrioritiesPage(ctx context.Context, baseDir string, refreshed []*api.Ticket) {
	if err := writePrioritiesPage(baseDir, refreshed, time.Now()); err != nil {
		slog.WarnContext(ctx, "failed to refresh priorities page after push", "error", err)
	}
}
```

In `refreshAfterPush`, change the ending from:

```go
	if err := state.Save(baseDir); err != nil {
		return fmt.Errorf("saving state: %w", err)
	}

	return nil
```

to:

```go
	if err := state.Save(baseDir); err != nil {
		return fmt.Errorf("saving state: %w", err)
	}

	tryWritePrioritiesPage(ctx, baseDir, refreshed)

	return nil
```

`writePrioritiesPage` is unexported in `slowmo/sync/pull.go` — same package, directly callable. All imports used (`context`, `time`, `log/slog`, `api`) already exist in `push.go`.

- [ ] **Step 4: Run the test to verify it passes**

Run: `just test -run TestPushTicketRefreshesPrioritiesPage ./slowmo/sync/...`
Expected: PASS

- [ ] **Step 5: Run the full sync package tests and scoped lint**

Run: `just test ./slowmo/sync/...`
Expected: all PASS (existing push/pull tests must not regress)

Run: `go tool golangci-lint run ./slowmo/sync/...`
Expected: no issues

- [ ] **Step 6: Commit**

```bash
git add slowmo/sync/push.go slowmo/sync/push_test.go
git commit -m "feat(sync): regenerate priorities.md after every yaml push"
```

---

### Task 2: Lock in best-effort behavior when the page write fails

**Files:**
- Test: `slowmo/sync/push_test.go` (append)

- [ ] **Step 1: Write the test**

A directory occupying the `priorities.md` path makes `os.WriteFile` fail; the push must still succeed.

```go
func TestPushSucceedsWhenPrioritiesPageWriteFails(t *testing.T) {
	t.Parallel()

	baseDir := t.TempDir()

	rootID := "019632ab-0000-7000-8000-00000000000b"
	rootShort := ShortID(rootID)
	rootDir := TicketDir(baseDir, rootShort)

	if err := os.MkdirAll(rootDir, dirPerm); err != nil {
		t.Fatal(err)
	}

	// A directory at the priorities.md path makes the page write fail.
	if err := os.MkdirAll(PrioritiesPath(baseDir), dirPerm); err != nil {
		t.Fatal(err)
	}

	root := &api.Ticket{Id: rootID, Description: "root"}
	c := &mockPushClient{tickets: []*api.Ticket{root}}

	rootYAML := "slowmo: true\ndescription: root\nnotes: ./notes.slowmo.md\nchild_tickets: []\n"
	if err := os.WriteFile(TicketYAMLPath(rootDir), []byte(rootYAML), filePerm); err != nil {
		t.Fatal(err)
	}

	state := &State{Tickets: map[string]TicketState{
		rootShort: {FullID: rootID},
	}}
	if err := state.Save(baseDir); err != nil {
		t.Fatal(err)
	}

	if err := Push(t.Context(), c, TicketYAMLPath(rootDir), time.UTC, baseDir); err != nil {
		t.Fatalf("push must succeed even when the priorities page cannot be written: %v", err)
	}
}
```

- [ ] **Step 2: Run the test**

Run: `just test -run TestPushSucceedsWhenPrioritiesPageWriteFails ./slowmo/sync/...`
Expected: PASS. Task 1's `tryWritePrioritiesPage` already swallows the error, so this passes immediately — it is a regression guard. If it FAILS, the Task 1 implementation is propagating the write error; fix `tryWritePrioritiesPage` so it only logs (`slog.WarnContext`) and returns nothing.

- [ ] **Step 3: Run scoped lint**

Run: `go tool golangci-lint run ./slowmo/sync/...`
Expected: no issues

- [ ] **Step 4: Commit**

```bash
git add slowmo/sync/push_test.go
git commit -m "test(sync): pin best-effort priorities page write on push"
```

---

### Task 3: Full verification

**Files:** none new — repo-wide checks.

- [ ] **Step 1: Format**

Run: `just format`
Expected: no diff (check with `git status --porcelain`); if files changed, inspect with `git diff` — only formatting of the files we touched is acceptable.

- [ ] **Step 2: Full lint (golangci-lint + nilaway)**

Run: `just lint`
Expected: no issues

- [ ] **Step 3: Full test suite**

Run: `just test`
Expected: all packages PASS

- [ ] **Step 4: Commit any formatting fallout**

Only if Step 1 changed files:

```bash
git add -u
git commit -m "style: gofumpt/goimports formatting"
```
