# priorities.md sync + reorder-on-save Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** `slowmo sync pull` writes an editable `priorities.md` page (the `slowmo reorder` page, using short IDs); saving it in Vim applies the reorder via `slowmo sync push`.

**Architecture:** Extract the reorder page build/parse into exported, ID-renderer-parameterized helpers in `slowmo/tickets`, reused by both the existing editor flow (full UUIDs) and the new sync flow (8-char short IDs). `sync.Pull` writes the page at the data-dir root; `sync.Push` detects the priorities filename and applies the parsed reorder, mapping short IDs back to full UUIDs from the live open-ticket set.

**Tech Stack:** Go (Cobra CLI, gRPC client wrappers), Vimscript plugin. Tests are standard `go test` table/double style; run with `just test` and `just lint` inside the worktree.

**Working directory:** `/home/matt/repos/slowmonster/trees/priorities-md-sync` (worktree on branch `priorities-md-sync`, already created). All paths below are relative to that directory.

**Convention note (read before starting):** The user-level CLAUDE.md says every function takes `ctx context.Context` first. The `slowmo/sync` and `slowmo/tickets` packages do **not** follow this — `Pull`, `Push`, `doPush`, `reorderTickets`, and the `client.TicketClient` convenience methods (`GetTickets`, `ReorderTickets`) are all context-free and use `context.Background()` internally. Per "follow existing patterns when working in an existing codebase," the new functions here match the surrounding context-free style. The new pure helpers (`BuildReorderPage`, `ParseReorderPage`) have no downstream call needing a context anyway. Do **not** add `ctx` parameters to these functions.

---

## File Structure

**Modified:**
- `slowmo/tickets/reorder.go` — add exported `BuildReorderPage`, `ParseReorderPage`, `FilterOpen`; parameterize `formatGroupedTickets` with an ID renderer; rewire `reorderTickets`.
- `slowmo/tickets/reorder_test.go` — add a `BuildReorderPage` test; existing tests still pass unchanged.
- `slowmo/sync/paths.go` — add `PrioritiesFileName`, `PrioritiesPath`, `PrioritiesErrorsPath`.
- `slowmo/sync/pull.go` — write `priorities.md` during pull (new `writePrioritiesPage` helper).
- `slowmo/sync/push.go` — dispatch on filename in `Push`; add `applyPriorities` and `writePrioritiesResult`.
- `slowmo/sync/pull_test.go` — test `writePrioritiesPage`.
- `slowmo/sync/push_test.go` — extend `mockPushClient`; test `applyPriorities` happy path and error-file behavior.
- `vim/plugin/slowmo.vim` — add `BufWritePost priorities.md` autocmd.

No new files are created.

---

## Task 1: Parameterize and export the reorder page build/parse

**Files:**
- Modify: `slowmo/tickets/reorder.go`
- Test: `slowmo/tickets/reorder_test.go`

The current `formatGroupedTickets` hardcodes `t.GetId()`. We add an ID-renderer param, expose `BuildReorderPage`/`ParseReorderPage`/`FilterOpen`, and rewire `reorderTickets`. The editor flow keeps using full UUIDs, so all existing reorder tests must continue to pass.

- [ ] **Step 1: Write the failing test for `BuildReorderPage` with a short-ID renderer**

Add to `slowmo/tickets/reorder_test.go`:

```go
func TestBuildReorderPageShortIDs(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 6, 7, 12, 0, 0, 0, time.UTC)

	openTickets := []*api.Ticket{
		{Id: "00000000-0000-0000-0000-0000aaaaaaaa", Description: "First", Priority: int64Ptr(1)},
		{Id: "00000000-0000-0000-0000-0000bbbbbbbb", Description: "Second", Priority: int64Ptr(2)},
	}

	renderShort := func(t *api.Ticket) string {
		id := t.GetId()
		return id[len(id)-8:]
	}

	got := tickets.BuildReorderPage(openTickets, now, renderShort)

	want := "# Priority 1\naaaaaaaa: First\n\n# Priority 2\nbbbbbbbb: Second\n"
	if got != want {
		t.Errorf("BuildReorderPage:\n got: %q\nwant: %q", got, want)
	}
}
```

- [ ] **Step 2: Run the test to verify it fails**

Run: `just test -run TestBuildReorderPageShortIDs ./slowmo/tickets/`
Expected: FAIL — `undefined: tickets.BuildReorderPage`.

- [ ] **Step 3: Implement the refactor in `slowmo/tickets/reorder.go`**

Rename `filterOpen` to `FilterOpen` (exported) and update its doc comment. Find:

```go
func filterOpen(tickets []*api.Ticket) []*api.Ticket {
```

Replace with:

```go
// FilterOpen returns the tickets that have not been closed.
func FilterOpen(tickets []*api.Ticket) []*api.Ticket {
```

Add `BuildReorderPage` immediately above `groupTickets`:

```go
// BuildReorderPage groups open tickets into priority sections and renders the
// editable reorder page. renderID controls how each ticket is identified on its
// line: the editor flow passes the full UUID; the sync flow passes the short ID.
func BuildReorderPage(tickets []*api.Ticket, now time.Time, renderID func(*api.Ticket) string) string {
	groups := groupTickets(tickets, now)

	return formatGroupedTickets(groups, renderID)
}
```

Change `formatGroupedTickets` to take the renderer. Find:

```go
// formatGroupedTickets formats ticket groups with section headers.
func formatGroupedTickets(groups []ticketGroup) string {
```

Replace the signature with:

```go
// formatGroupedTickets formats ticket groups with section headers, identifying
// each ticket with renderID.
func formatGroupedTickets(groups []ticketGroup, renderID func(*api.Ticket) string) string {
```

Inside that function, find:

```go
		for _, t := range g.Tickets {
			fmt.Fprintf(&b, "%s: %s\n", t.GetId(), t.GetDescription())
		}
```

Replace with:

```go
		for _, t := range g.Tickets {
			fmt.Fprintf(&b, "%s: %s\n", renderID(t), t.GetDescription())
		}
```

Rename `parseSectionedContent` to `ParseReorderPage` (exported). Find:

```go
// parseSectionedContent parses edited content with section headers.
// Returns ticket orders (with priority from section and overall order)
// and IDs of tickets that were removed (to be cleared).
func parseSectionedContent(content string, validIDs map[string]bool) ([]client.TicketOrder, []string, error) {
```

Replace with:

```go
// ParseReorderPage parses edited reorder-page content with section headers.
// Returns ticket orders (with priority from section and overall order) and the
// IDs of tickets that were removed (to be cleared). The IDs in the result are
// whatever identifier appeared in the content (full UUID or short ID); callers
// using short IDs are responsible for mapping them back to full IDs.
func ParseReorderPage(content string, validIDs map[string]bool) ([]client.TicketOrder, []string, error) {
```

Now rewire `reorderTickets`. Find:

```go
	groups := groupTickets(openTickets, now)
	content := formatGroupedTickets(groups)

	edited, err := u.Edit([]byte(content), ".txt")
```

Replace with:

```go
	content := BuildReorderPage(openTickets, now, func(t *api.Ticket) string { return t.GetId() })

	edited, err := u.Edit([]byte(content), ".txt")
```

And update the two other internal references in `reorderTickets`: change `openTickets := filterOpen(allTickets)` to `openTickets := FilterOpen(allTickets)`, and change `orders, clearIDs, err := parseSectionedContent(string(edited), openIDs)` to `orders, clearIDs, err := ParseReorderPage(string(edited), openIDs)`.

- [ ] **Step 4: Run the new test and the full tickets suite**

Run: `just test ./slowmo/tickets/`
Expected: PASS — `TestBuildReorderPageShortIDs` passes and all existing reorder tests (`TestReorderHappyPath`, `TestReorderPreservesSections`, `TestReorderMovesBetweenSections`, etc.) still pass.

- [ ] **Step 5: Commit**

```bash
git add slowmo/tickets/reorder.go slowmo/tickets/reorder_test.go
git commit -m "refactor(tickets): export ID-parameterized reorder page build/parse"
```

---

## Task 2: Add priorities path helpers to the sync package

**Files:**
- Modify: `slowmo/sync/paths.go`
- Test: `slowmo/sync/paths_test.go` (create)

- [ ] **Step 1: Write the failing test**

Create `slowmo/sync/paths_test.go`:

```go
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
```

- [ ] **Step 2: Run the test to verify it fails**

Run: `just test -run TestPrioritiesPaths ./slowmo/sync/`
Expected: FAIL — `undefined: PrioritiesPath`.

- [ ] **Step 3: Implement in `slowmo/sync/paths.go`**

In the `const` block at the top, add the filename constant. Find:

```go
const (
	ticketsDir    = "slowmo/tickets"
	reportsSubdir = "reports"
	shortIDLen    = 8
```

Replace with:

```go
const (
	ticketsDir    = "slowmo/tickets"
	reportsSubdir = "reports"
	shortIDLen    = 8

	// PrioritiesFileName is the editable reorder page written at the data-dir root.
	PrioritiesFileName = "priorities.md"

	// prioritiesErrorsFileName holds the last apply error for the priorities page.
	prioritiesErrorsFileName = "priorities.errors.md"
```

Add these two functions at the end of the file:

```go
// PrioritiesPath returns the path to the editable priorities page at the
// data-dir root.
func PrioritiesPath(baseDir string) string {
	return filepath.Join(baseDir, PrioritiesFileName)
}

// PrioritiesErrorsPath returns the path to the sibling file that records the
// most recent failure to apply the priorities page.
func PrioritiesErrorsPath(baseDir string) string {
	return filepath.Join(baseDir, prioritiesErrorsFileName)
}
```

- [ ] **Step 4: Run the test to verify it passes**

Run: `just test -run TestPrioritiesPaths ./slowmo/sync/`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add slowmo/sync/paths.go slowmo/sync/paths_test.go
git commit -m "feat(sync): add priorities page path helpers"
```

---

## Task 3: Generate priorities.md during pull

**Files:**
- Modify: `slowmo/sync/pull.go`
- Test: `slowmo/sync/pull_test.go`

`writePrioritiesPage` is a package-internal helper taking the base dir, all tickets, and `now` — tested directly (mirroring how `writeReports` is tested directly rather than via the full `Pull`).

- [ ] **Step 1: Write the failing test**

Add to `slowmo/sync/pull_test.go`:

```go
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
```

`int64Ptr` is not defined in the `sync` test package. Add this helper to `slowmo/sync/pull_test.go` (near the top, after the imports):

```go
func int64Ptr(i int64) *int64 { return &i }
```

- [ ] **Step 2: Run the test to verify it fails**

Run: `just test -run TestWritePrioritiesPage ./slowmo/sync/`
Expected: FAIL — `undefined: writePrioritiesPage`.

- [ ] **Step 3: Implement `writePrioritiesPage` and call it from `Pull`**

In `slowmo/sync/pull.go`, add `"git.sr.ht/~mr_mattr/slowmonster/slowmo/tickets"` to the import block if not already present (it is already imported — confirm the import `"git.sr.ht/~mr_mattr/slowmonster/slowmo/tickets"` exists; it does, used for `tickets.SortForDisplay`).

Add the helper function (place it after `writeAllTrees`):

```go
// writePrioritiesPage renders the editable reorder page for the open tickets,
// identifying each by short ID, and writes it to the data-dir root. It mirrors
// the page produced by `slowmo reorder`.
func writePrioritiesPage(baseDir string, allTickets []*api.Ticket, now time.Time) error {
	content := tickets.BuildReorderPage(
		tickets.FilterOpen(allTickets),
		now,
		func(t *api.Ticket) string { return ShortID(t.GetId()) },
	)

	if err := os.WriteFile(PrioritiesPath(baseDir), []byte(content), filePerm); err != nil {
		return fmt.Errorf("writing priorities page: %w", err)
	}

	return nil
}
```

Call it from `Pull`, after the tree write and before `finalizePull`. Find this block in `Pull`:

```go
	if writeErr := writeAllTrees(baseDir, rootTickets, childrenByParent, timesByTicket, amountsByTicket, state, serverShortIDs, loc); writeErr != nil {
		return writeErr
	}

	return finalizePull(c, baseDir, state, serverShortIDs, loc, len(allTickets))
```

Replace with:

```go
	if writeErr := writeAllTrees(baseDir, rootTickets, childrenByParent, timesByTicket, amountsByTicket, state, serverShortIDs, loc); writeErr != nil {
		return writeErr
	}

	if err := writePrioritiesPage(baseDir, allTickets, time.Now()); err != nil {
		return err
	}

	return finalizePull(c, baseDir, state, serverShortIDs, loc, len(allTickets))
```

- [ ] **Step 4: Run the test to verify it passes**

Run: `just test -run TestWritePrioritiesPage ./slowmo/sync/`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add slowmo/sync/pull.go slowmo/sync/pull_test.go
git commit -m "feat(sync): write priorities.md during pull"
```

---

## Task 4: Apply priorities.md on push

**Files:**
- Modify: `slowmo/sync/push.go`
- Test: `slowmo/sync/push_test.go`

`Push` dispatches on the filename. `applyPriorities` reads the file, fetches the live open set, parses with short-ID `validIDs`, maps short→full, and calls `ReorderTickets`. `writePrioritiesResult` records or clears the sibling error file.

- [ ] **Step 1: Extend the test double and write the failing tests**

In `slowmo/sync/push_test.go`, extend `mockPushClient` to expose tickets and capture the reorder call. Find:

```go
type mockPushClient struct {
	created []*api.Ticket
	updated []*api.Ticket
}

func (m *mockPushClient) GetTickets() ([]*api.Ticket, error) { return nil, nil }
```

Replace with:

```go
type mockPushClient struct {
	created []*api.Ticket
	updated []*api.Ticket
	tickets []*api.Ticket

	reorderedOrders []client.TicketOrder
	clearedIDs      []string
}

func (m *mockPushClient) GetTickets() ([]*api.Ticket, error) { return m.tickets, nil }
```

And find:

```go
func (m *mockPushClient) DeleteTicket(*api.Ticket) error                      { return nil }
func (m *mockPushClient) ReorderTickets([]client.TicketOrder, []string) error { return nil }
```

Replace with:

```go
func (m *mockPushClient) DeleteTicket(*api.Ticket) error { return nil }
func (m *mockPushClient) ReorderTickets(orders []client.TicketOrder, clearIDs []string) error {
	m.reorderedOrders = orders
	m.clearedIDs = clearIDs

	return nil
}
```

Now add the two tests:

```go
func TestApplyPrioritiesMapsShortToFull(t *testing.T) {
	t.Parallel()

	baseDir := t.TempDir()

	fullA := "00000000-0000-0000-0000-0000aaaaaaaa"
	fullB := "00000000-0000-0000-0000-0000bbbbbbbb"

	c := &mockPushClient{tickets: []*api.Ticket{
		{Id: fullA, Description: "First"},
		{Id: fullB, Description: "Second"},
	}}

	page := "# Priority 1\nbbbbbbbb: Second\naaaaaaaa: First\n"

	path := PrioritiesPath(baseDir)
	if err := os.WriteFile(path, []byte(page), 0o600); err != nil {
		t.Fatalf("write page: %v", err)
	}

	if err := Push(c, path, time.UTC, baseDir); err != nil {
		t.Fatalf("Push: %v", err)
	}

	want := []client.TicketOrder{
		{TicketID: fullB, Priority: 1, Order: 1},
		{TicketID: fullA, Priority: 1, Order: 2},
	}

	if len(c.reorderedOrders) != len(want) {
		t.Fatalf("got %d orders, want %d", len(c.reorderedOrders), len(want))
	}

	for i, o := range c.reorderedOrders {
		if o != want[i] {
			t.Errorf("order %d: got %+v, want %+v", i, o, want[i])
		}
	}
}

func TestApplyPrioritiesWritesErrorFileOnUnknownID(t *testing.T) {
	t.Parallel()

	baseDir := t.TempDir()

	c := &mockPushClient{tickets: []*api.Ticket{
		{Id: "00000000-0000-0000-0000-0000aaaaaaaa", Description: "First"},
	}}

	page := "# Priority 1\nzzzzzzzz: Bogus\n"

	path := PrioritiesPath(baseDir)
	if err := os.WriteFile(path, []byte(page), 0o600); err != nil {
		t.Fatalf("write page: %v", err)
	}

	err := Push(c, path, time.UTC, baseDir)
	if err == nil {
		t.Fatal("expected error for unknown short ID")
	}

	if _, statErr := os.Stat(PrioritiesErrorsPath(baseDir)); statErr != nil {
		t.Errorf("expected priorities.errors.md to be written: %v", statErr)
	}

	// A subsequent successful apply must remove the error file.
	good := "# Priority 1\naaaaaaaa: First\n"
	if writeErr := os.WriteFile(path, []byte(good), 0o600); writeErr != nil {
		t.Fatalf("rewrite page: %v", writeErr)
	}

	if pushErr := Push(c, path, time.UTC, baseDir); pushErr != nil {
		t.Fatalf("Push (good): %v", pushErr)
	}

	if _, statErr := os.Stat(PrioritiesErrorsPath(baseDir)); !os.IsNotExist(statErr) {
		t.Errorf("expected priorities.errors.md removed; stat err=%v", statErr)
	}
}
```

Confirm `slowmo/sync/push_test.go` imports `"os"`. If not present, add `"os"` to its import block (it already imports `testing`, `time`, the `api` package, and `client`).

- [ ] **Step 2: Run the tests to verify they fail**

Run: `just test -run 'TestApplyPriorities' ./slowmo/sync/`
Expected: FAIL — the `Push` dispatch and `applyPriorities` do not exist yet (the priorities file currently falls through to `doPush`, which errors differently and does not record reorder orders).

- [ ] **Step 3: Implement the dispatch and apply logic in `slowmo/sync/push.go`**

Add `"git.sr.ht/~mr_mattr/slowmonster/slowmo/tickets"` to the imports if not present (it is already imported — used by `loadLocalTicket`/`FileTicketToAPI`). Confirm `"os"` and `"path/filepath"` are imported (they are).

Replace the body of `Push`. Find:

```go
func Push(c PushClient, yamlPath string, loc *time.Location, dataDirOverride string) error {
	absPath, err := filepath.Abs(yamlPath)
	if err != nil {
		return fmt.Errorf("resolving absolute path: %w", err)
	}

	pushErr := doPush(c, absPath, loc, dataDirOverride)
	if pushErr != nil {
		writeSyncErrors(absPath, pushErr, loc)
	}

	return pushErr
}
```

Replace with:

```go
func Push(c PushClient, yamlPath string, loc *time.Location, dataDirOverride string) error {
	absPath, err := filepath.Abs(yamlPath)
	if err != nil {
		return fmt.Errorf("resolving absolute path: %w", err)
	}

	if filepath.Base(absPath) == PrioritiesFileName {
		applyErr := applyPriorities(c, absPath)
		writePrioritiesResult(absPath, applyErr)

		return applyErr
	}

	pushErr := doPush(c, absPath, loc, dataDirOverride)
	if pushErr != nil {
		writeSyncErrors(absPath, pushErr, loc)
	}

	return pushErr
}
```

Add `applyPriorities` and `writePrioritiesResult` (place them after `Push`):

```go
// applyPriorities reads the edited priorities page, resolves its short IDs
// against the live open-ticket set, and applies the reorder. The page uses the
// same sectioned format as `slowmo reorder`.
func applyPriorities(c PushClient, path string) error {
	content, err := os.ReadFile(path) //nolint:gosec // path is the user's local priorities page
	if err != nil {
		return fmt.Errorf("reading priorities page: %w", err)
	}

	allTickets, err := c.GetTickets()
	if err != nil {
		return fmt.Errorf("fetching tickets: %w", err)
	}

	open := tickets.FilterOpen(allTickets)

	shortToFull := make(map[string]string, len(open))
	validIDs := make(map[string]bool, len(open))

	for _, t := range open {
		sid := ShortID(t.GetId())
		shortToFull[sid] = t.GetId()
		validIDs[sid] = true
	}

	orders, clearIDs, err := tickets.ParseReorderPage(string(content), validIDs)
	if err != nil {
		return fmt.Errorf("parsing priorities page: %w", err)
	}

	for i := range orders {
		orders[i].TicketID = shortToFull[orders[i].TicketID]
	}

	fullClearIDs := make([]string, len(clearIDs))
	for i, sid := range clearIDs {
		fullClearIDs[i] = shortToFull[sid]
	}

	if err := c.ReorderTickets(orders, fullClearIDs); err != nil {
		return fmt.Errorf("reordering tickets: %w", err)
	}

	return nil
}

// writePrioritiesResult records an apply failure to the sibling error file, or
// removes a stale error file after a successful apply. Both operations are
// best-effort: the priorities push runs silently from Vim.
func writePrioritiesResult(path string, applyErr error) {
	errPath := PrioritiesErrorsPath(filepath.Dir(path))

	if applyErr != nil {
		_ = os.WriteFile(errPath, []byte(applyErr.Error()+"\n"), filePerm) //nolint:errcheck,gosec // best-effort error surfacing

		return
	}

	_ = os.Remove(errPath) //nolint:errcheck // best-effort: nothing to clear if absent
}
```

- [ ] **Step 4: Run the tests to verify they pass**

Run: `just test -run 'TestApplyPriorities' ./slowmo/sync/`
Expected: PASS — both `TestApplyPrioritiesMapsShortToFull` and `TestApplyPrioritiesWritesErrorFileOnUnknownID` pass. Then run the whole sync suite to confirm no regression in existing push/pull tests: `just test ./slowmo/sync/` → PASS.

- [ ] **Step 5: Commit**

```bash
git add slowmo/sync/push.go slowmo/sync/push_test.go
git commit -m "feat(sync): apply priorities.md reorder on push"
```

---

## Task 5: Vim plugin trigger

**Files:**
- Modify: `vim/plugin/slowmo.vim`

No automated test (Vimscript); verify by inspection. The new autocmd matches the bare filename `priorities.md` and pushes the saved file silently.

- [ ] **Step 1: Add the autocmd**

In `vim/plugin/slowmo.vim`, find the end of the `augroup slowmo` block:

```vim
  " Notes files: push the parent ticket on save.
  autocmd BufWritePost */notes.slowmo.md silent !slowmo sync push --file %:p:h/ticket.slowmo.yaml
augroup END
```

Replace with:

```vim
  " Notes files: push the parent ticket on save.
  autocmd BufWritePost */notes.slowmo.md silent !slowmo sync push --file %:p:h/ticket.slowmo.yaml

  " Priorities page: apply the reorder on save.
  autocmd BufWritePost priorities.md silent !slowmo sync push --file %:p
augroup END
```

- [ ] **Step 2: Verify by inspection**

Run: `grep -n "priorities.md" vim/plugin/slowmo.vim`
Expected: shows the new autocmd line inside the augroup.

- [ ] **Step 3: Commit**

```bash
git add vim/plugin/slowmo.vim
git commit -m "feat(vim): apply reorder when priorities.md is saved"
```

---

## Task 6: Full verification

**Files:** none (verification only).

- [ ] **Step 1: Run the full test suite**

Run: `just test`
Expected: PASS — `go test -race ./...` is green across the module.

- [ ] **Step 2: Run the full linter**

Run: `just lint`
Expected: PASS — `golangci-lint` and `nilaway` report no issues on the changed files. If a tool is missing from PATH, run via `nix-shell` per the user-level CLAUDE.md, then re-run.

- [ ] **Step 3: Confirm the branch state**

Run: `git log --oneline main..HEAD`
Expected: the spec commit plus the five feature commits from Tasks 1–5, in order.

---

## Self-Review notes (for the executor)

- **Spec coverage:** Task 1 = shared `BuildReorderPage`/`ParseReorderPage` (spec §1); Task 2 = path helpers (spec §2); Task 3 = pull writes the page with short IDs (spec §2/§3); Task 4 = push dispatch, short→full mapping, error file (spec §3/§4); Task 5 = Vim autocmd (spec §5); Task 6 = testing/lint (spec §6). All spec requirements map to a task.
- **Type consistency:** the renderer signature `func(*api.Ticket) string` is identical in `BuildReorderPage`, `formatGroupedTickets`, `reorderTickets`, `writePrioritiesPage`, and `applyPriorities`. `ParseReorderPage` returns `([]client.TicketOrder, []string, error)` everywhere it's called. `PrioritiesFileName`/`PrioritiesPath`/`PrioritiesErrorsPath` names are used consistently across paths.go, pull.go, push.go, and the tests.
- **Out of scope (do not implement):** `gf` navigation from short IDs, `.state.json` tracking of `priorities.md`, generating the page when there are zero tickets (pull returns early before `writePrioritiesPage` in that case).
