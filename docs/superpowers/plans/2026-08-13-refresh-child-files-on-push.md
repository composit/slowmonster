# Refresh Changed Child Files On Parent Push Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** After a `ticket.slowmo.yaml` push changes an existing child's priority, rewrite that child's own `ticket.slowmo.yaml` from fresh server state so it isn't stale until the next pull.

**Architecture:** `pushChildChanges` (`slowmo/sync/push.go`) already applies child priority changes to the server; it will now also return the full IDs of existing children whose priority actually changed. `doPush` threads that slice into `refreshAfterPush`, which — after its existing parent/priorities refresh — calls a new best-effort `tryRefreshChildFiles`. That helper rewrites each changed child's file via the existing `MarshalFileTicket`, the exact downward mirror of the existing `refreshParentFile`.

**Tech Stack:** Go, the `slowmo/sync` package internals (`MarshalFileTicket`, `writePrioritiesPage`, `State`), `slowmo/tickets` (`FindChildren`, `SortByOrder`), stdlib `testing` with the package's `mockPushClient`.

**Spec:** `docs/superpowers/specs/2026-08-13-refresh-child-files-on-push-design.md`

**Worktree:** `trees/refresh-child-files-on-push` (branch `refresh-child-files-on-push`). All commands below run from the worktree root.

## Global Constraints

- Tests in this package use `//nolint:testpackage` (they need package internals) — append to the existing `slowmo/sync/push_test.go`, do not create a new `_test` package.
- `paralleltest` linter: `t.Parallel()` must be the first statement of every test. `wsl` linter: blank lines between logical blocks. Match the style of the existing tests in `push_test.go` exactly.
- `go test` must run with `-race` — use `just test`, which does this.
- Lint before every commit: `go tool golangci-lint run ./slowmo/sync/...`.
- Every function takes `context.Context` as its first parameter, named `ctx`, threaded to all downstream calls. Every error from a call is checked.

---

### Task 1: Rewrite changed child files after a parent push

**Files:**
- Modify: `slowmo/sync/push.go` — signature of `pushChildChanges` (~line 468) and its callsite in `doPush` (~line 168); signature of `refreshAfterPush` (~line 252) and its callsite in `doPush` (~line 176); add a call inside `refreshAfterPush` after `writeNewChildFiles` (~line 296); add three helpers (`int64PtrEqual`, `changedPriorityChildIDs`, `tryRefreshChildFiles`, `refreshChildFile`).
- Modify: `slowmo/sync/push_test.go` — update the 6 existing direct `pushChildChanges` callsites to the new two-value return; append the new test.

**Interfaces:**
- Produces: `pushChildChanges(ctx, c, ft, ticketID, allTickets, state, loc) ([]string, error)` — the `[]string` is the full IDs of existing children whose priority changed.
- Produces: `refreshAfterPush(ctx, c, absPath, ticketDir, baseDir, fullID, shortID string, changedChildIDs []string, state *State, loc *time.Location) error`.
- Produces: `refreshChildFile(ctx, c, ticketDir string, parent, child *api.Ticket, refreshed []*api.Ticket, state *State, loc *time.Location) error`.
- Consumes: `MarshalFileTicket(t, children, times, amounts, loc, parent)`, `tickets.FindChildren`, `tickets.SortByOrder`, `TicketYAMLPath`, `ShortID`, `filePerm` (all existing in the package).

- [ ] **Step 1: Write the failing test**

Append to `slowmo/sync/push_test.go`. It pushes a **parent** yaml whose `child_tickets` entry assigns `p2` to an existing child that currently has no priority, and asserts the child's *own* file now shows `priority: 2`.

```go
func TestPushParentRefreshesChangedChildFile(t *testing.T) {
	t.Parallel()

	baseDir := t.TempDir()

	parentID := "019632ab-0000-7000-8000-0000000000d1"
	childID := "019632ab-0000-7000-8000-0000d1c14514"
	parentShort := ShortID(parentID) // "000000d1"
	childShort := ShortID(childID)   // "d1c14514"

	parentDir := TicketDir(baseDir, parentShort)
	childDir := TicketDir(baseDir, parentShort, childShort)

	if err := os.MkdirAll(childDir, dirPerm); err != nil {
		t.Fatal(err)
	}

	childOrder := float64(1)
	childUpdatedAt := int64(100)
	parent := &api.Ticket{Id: parentID, Description: "parent"}
	child := &api.Ticket{
		Id: childID, Description: "open child", ParentId: &parentID,
		Order: &childOrder, UpdatedAt: childUpdatedAt,
	}

	c := &mockPushClient{tickets: []*api.Ticket{parent, child}}

	// Parent file lists the child with a new priority (p2).
	parentYAML := "slowmo: true\ndescription: parent\nnotes: ./notes.slowmo.md\n" +
		"child_tickets:\n  - ./" + childShort + "/ticket.slowmo.yaml - p2 - open child\n"
	if err := os.WriteFile(TicketYAMLPath(parentDir), []byte(parentYAML), filePerm); err != nil {
		t.Fatal(err)
	}

	// Child file currently has no priority.
	childYAML := "slowmo: true\ndescription: open child\nnotes: ./notes.slowmo.md\nchild_tickets: []\n"
	if err := os.WriteFile(TicketYAMLPath(childDir), []byte(childYAML), filePerm); err != nil {
		t.Fatal(err)
	}

	state := &State{Tickets: map[string]TicketState{
		parentShort: {FullID: parentID},
		childShort:  {FullID: childID, UpdatedAt: childUpdatedAt},
	}}
	if err := state.Save(baseDir); err != nil {
		t.Fatal(err)
	}

	if err := Push(t.Context(), c, TicketYAMLPath(parentDir), time.UTC, baseDir); err != nil {
		t.Fatalf("Push returned error: %v", err)
	}

	got, readErr := os.ReadFile(TicketYAMLPath(childDir))
	if readErr != nil {
		t.Fatal(readErr)
	}

	if !strings.Contains(string(got), "priority: 2") {
		t.Errorf("child file not refreshed with new priority:\n%s", got)
	}
}
```

All imports used (`os`, `strings`, `time`, `api`) are already imported by `push_test.go`.

- [ ] **Step 2: Run the test to verify it fails**

Run: `just test -run TestPushParentRefreshesChangedChildFile ./slowmo/sync/...`
Expected: FAIL with `child file not refreshed with new priority:` — the child file still has no `priority:` line because nothing rewrites it yet. (It must compile and run: the test does not call `pushChildChanges` directly, so the not-yet-changed signature does not affect it.)

- [ ] **Step 3: Implement the code**

**3a.** In `slowmo/sync/push.go`, add a nullable-int64 equality helper (the `tickets` package's copy is unexported). Place it immediately above `pushChildChanges`:

```go
// int64PtrEqual reports whether two nullable int64s hold the same value.
func int64PtrEqual(a, b *int64) bool {
	if a == nil || b == nil {
		return a == b
	}

	return *a == *b
}

// changedPriorityChildIDs returns the full IDs of existing children whose
// desired priority (from the parent's child_tickets entries, after stale ones
// were dropped) differs from the server's current value. These are the children
// whose own ticket.slowmo.yaml must be rewritten after the push.
func changedPriorityChildIDs(priorities map[string]*int64, childByID map[string]*api.Ticket) []string {
	var changed []string

	for fullID, desired := range priorities {
		child, ok := childByID[fullID]
		if ok && !int64PtrEqual(desired, child.Priority) {
			changed = append(changed, fullID)
		}
	}

	return changed
}
```

**3b.** Change the `pushChildChanges` signature and returns. Its current signature is:

```go
func pushChildChanges(ctx context.Context, c PushClient, ft *FileTicket, ticketID string, allTickets []*api.Ticket, state *State, _ *time.Location) error {
```

Change the return type to `([]string, error)`:

```go
func pushChildChanges(ctx context.Context, c PushClient, ft *FileTicket, ticketID string, allTickets []*api.Ticket, state *State, _ *time.Location) ([]string, error) {
```

Inside the body, right after the `dropStalePriorities(ctx, priorities, childByID, state)` line, capture the changed set:

```go
	dropStalePriorities(ctx, priorities, childByID, state)

	changed := changedPriorityChildIDs(priorities, childByID)
```

Then update every `return` in the function:
- The `ApplyOrderUpdates` error path — change `return fmt.Errorf("updating child order: %w", err)` to `return nil, fmt.Errorf("updating child order: %w", err)`.
- The `CreateTicket` error path in the new-children loop — change `return fmt.Errorf("creating child ticket %q: %w", desc, err)` to `return nil, fmt.Errorf("creating child ticket %q: %w", desc, err)`.
- The final `return nil` — change to `return changed, nil`.

**3c.** Update the `doPush` callsite. The current block (~line 168) is:

```go
	if err := pushChildChanges(ctx, c, &ft, fullID, allTickets, state, loc); err != nil {
		return fmt.Errorf("updating children: %w", err)
	}
```

Change it to capture the changed IDs:

```go
	changedChildIDs, err := pushChildChanges(ctx, c, &ft, fullID, allTickets, state, loc)
	if err != nil {
		return fmt.Errorf("updating children: %w", err)
	}
```

And change the final `return` of `doPush` (~line 176) from:

```go
	return refreshAfterPush(ctx, c, absPath, ticketDir, baseDir, fullID, shortID, state, loc)
```

to:

```go
	return refreshAfterPush(ctx, c, absPath, ticketDir, baseDir, fullID, shortID, changedChildIDs, state, loc)
```

**3d.** Change the `refreshAfterPush` signature to accept `changedChildIDs`. Current:

```go
func refreshAfterPush(
	ctx context.Context,
	c PushClient,
	absPath, ticketDir, baseDir, fullID, shortID string,
	state *State,
	loc *time.Location,
) error {
```

New:

```go
func refreshAfterPush(
	ctx context.Context,
	c PushClient,
	absPath, ticketDir, baseDir, fullID, shortID string,
	changedChildIDs []string,
	state *State,
	loc *time.Location,
) error {
```

Inside `refreshAfterPush`, immediately after the existing `writeNewChildFiles` block:

```go
	if err := writeNewChildFiles(ctx, ticketDir, refreshedTicket, children, state, loc); err != nil {
		return err
	}
```

add:

```go
	tryRefreshChildFiles(ctx, c, ticketDir, refreshedTicket, children, changedChildIDs, refreshed, state, loc)
```

**3e.** Add the two new helpers. Place them immediately after `refreshParentFile` (after its closing brace, ~line 410):

```go
// tryRefreshChildFiles rewrites the on-disk ticket.slowmo.yaml of each existing
// child whose priority was changed by this push, from fresh server state. It is
// best-effort: a failure to refresh a child file is logged but never fails the
// parent's push, since a stale child is only the pre-existing behavior.
func tryRefreshChildFiles(
	ctx context.Context,
	c PushClient,
	ticketDir string,
	parent *api.Ticket,
	children []*api.Ticket,
	changedChildIDs []string,
	refreshed []*api.Ticket,
	state *State,
	loc *time.Location,
) {
	if len(changedChildIDs) == 0 {
		return
	}

	changed := make(map[string]bool, len(changedChildIDs))
	for _, id := range changedChildIDs {
		changed[id] = true
	}

	for _, child := range children {
		if !changed[child.GetId()] {
			continue
		}

		if err := refreshChildFile(ctx, c, ticketDir, parent, child, refreshed, state, loc); err != nil {
			slog.WarnContext(ctx, "failed to refresh child ticket file after push",
				"child", ShortID(child.GetId()), "error", err)
		}
	}
}

// refreshChildFile rewrites one child's ticket.slowmo.yaml from fresh server
// state so a priority just changed via the parent's child_tickets list is
// reflected in the child's own file. It is the downward mirror of
// refreshParentFile and is best-effort: callers log failures rather than
// failing the parent's push.
func refreshChildFile(
	ctx context.Context,
	c PushClient,
	ticketDir string,
	parent *api.Ticket,
	child *api.Ticket,
	refreshed []*api.Ticket,
	state *State,
	loc *time.Location,
) error {
	childID := child.GetId()
	childShortID := ShortID(childID)
	childDir := filepath.Join(ticketDir, childShortID)
	childYAML := TicketYAMLPath(childDir)

	if _, err := os.Stat(childYAML); err != nil {
		if os.IsNotExist(err) {
			return nil
		}

		return fmt.Errorf("stat child ticket file: %w", err)
	}

	grandchildren := tickets.FindChildren(refreshed, childID)
	tickets.SortByOrder(grandchildren)

	childTimes, err := c.GetTimes(ctx, &api.TimeQuery{TicketIds: []string{childID}})
	if err != nil {
		return fmt.Errorf("re-fetching child times: %w", err)
	}

	childAmounts, err := c.GetAmounts(ctx, &api.AmountQuery{TicketIds: []string{childID}})
	if err != nil {
		return fmt.Errorf("re-fetching child amounts: %w", err)
	}

	data, err := MarshalFileTicket(child, grandchildren, childTimes, childAmounts, loc, parent)
	if err != nil {
		return fmt.Errorf("marshaling child ticket: %w", err)
	}

	if err := os.WriteFile(childYAML, data, filePerm); err != nil {
		return fmt.Errorf("rewriting child ticket file: %w", err)
	}

	state.SetTicket(childShortID, childID, child.GetUpdatedAt())

	return nil
}
```

No new imports: `os`, `path/filepath`, `context`, `time`, `log/slog`, `fmt`, `api`, and `tickets` are all already imported by `push.go`.

**3f.** Fix the 6 existing direct `pushChildChanges` callsites in `slowmo/sync/push_test.go` so the package compiles. Each is currently `if err := pushChildChanges(...); err != nil {`. Change each to discard the new first return value:

```go
	if _, err := pushChildChanges(...); err != nil {
```

They are at (approximately) lines 136, 692, 748, 790, 832, 871. Concretely, replace every occurrence of `if err := pushChildChanges(` with `if _, err := pushChildChanges(` in `push_test.go`. (The new `TestPushParentRefreshesChangedChildFile` calls `Push`, not `pushChildChanges`, so it needs no change.)

- [ ] **Step 4: Run the new test to verify it passes**

Run: `just test -run TestPushParentRefreshesChangedChildFile ./slowmo/sync/...`
Expected: PASS

- [ ] **Step 5: Run the full sync package tests and scoped lint**

Run: `just test ./slowmo/sync/...`
Expected: all PASS (the 6 updated callsites and every existing push/pull test must still pass).

Run: `go tool golangci-lint run ./slowmo/sync/...`
Expected: no issues.

- [ ] **Step 6: Commit**

```bash
git add slowmo/sync/push.go slowmo/sync/push_test.go
git commit -m "feat(sync): refresh changed child files after a parent push"
```

---

### Task 2: Lock in best-effort behavior when a child file write fails

**Files:**
- Modify: `slowmo/sync/push_test.go` (append one test).

- [ ] **Step 1: Write the test**

A directory occupying the child's `ticket.slowmo.yaml` path makes `os.WriteFile` fail inside `refreshChildFile`; the parent push must still succeed.

```go
func TestPushParentSucceedsWhenChildRefreshFails(t *testing.T) {
	t.Parallel()

	baseDir := t.TempDir()

	parentID := "019632ab-0000-7000-8000-0000000000d2"
	childID := "019632ab-0000-7000-8000-0000d2c24514"
	parentShort := ShortID(parentID) // "000000d2"
	childShort := ShortID(childID)   // "d2c24514"

	parentDir := TicketDir(baseDir, parentShort)
	childDir := TicketDir(baseDir, parentShort, childShort)

	// A directory at the child's ticket.slowmo.yaml path makes the child file
	// write fail; refreshChildFile must swallow it.
	if err := os.MkdirAll(TicketYAMLPath(childDir), dirPerm); err != nil {
		t.Fatal(err)
	}

	childOrder := float64(1)
	childUpdatedAt := int64(100)
	parent := &api.Ticket{Id: parentID, Description: "parent"}
	child := &api.Ticket{
		Id: childID, Description: "open child", ParentId: &parentID,
		Order: &childOrder, UpdatedAt: childUpdatedAt,
	}

	c := &mockPushClient{tickets: []*api.Ticket{parent, child}}

	parentYAML := "slowmo: true\ndescription: parent\nnotes: ./notes.slowmo.md\n" +
		"child_tickets:\n  - ./" + childShort + "/ticket.slowmo.yaml - p2 - open child\n"
	if err := os.WriteFile(TicketYAMLPath(parentDir), []byte(parentYAML), filePerm); err != nil {
		t.Fatal(err)
	}

	state := &State{Tickets: map[string]TicketState{
		parentShort: {FullID: parentID},
		childShort:  {FullID: childID, UpdatedAt: childUpdatedAt},
	}}
	if err := state.Save(baseDir); err != nil {
		t.Fatal(err)
	}

	if err := Push(t.Context(), c, TicketYAMLPath(parentDir), time.UTC, baseDir); err != nil {
		t.Fatalf("push must succeed even when a child file cannot be written: %v", err)
	}
}
```

- [ ] **Step 2: Run the test**

Run: `just test -run TestPushParentSucceedsWhenChildRefreshFails ./slowmo/sync/...`
Expected: PASS. Task 1's `tryRefreshChildFiles` already swallows the error, so this passes immediately — it is a regression guard. If it FAILS, the Task 1 implementation is propagating the write error; ensure `tryRefreshChildFiles` only logs (`slog.WarnContext`) and never returns/propagates.

- [ ] **Step 3: Run scoped lint**

Run: `go tool golangci-lint run ./slowmo/sync/...`
Expected: no issues.

- [ ] **Step 4: Commit**

```bash
git add slowmo/sync/push_test.go
git commit -m "test(sync): pin best-effort child file refresh on parent push"
```

---

### Task 3: Full verification

**Files:** none new — repo-wide checks.

- [ ] **Step 1: Format**

Run: `just format`
Expected: no diff (check with `git status --porcelain`); if files changed, inspect with `git diff` — only formatting of the files we touched is acceptable.

- [ ] **Step 2: Full lint (golangci-lint + nilaway)**

Run: `just lint`
Expected: no issues.

- [ ] **Step 3: Full test suite**

Run: `just test`
Expected: all packages PASS.

- [ ] **Step 4: Commit any formatting fallout**

Only if Step 1 changed files:

```bash
git add -u
git commit -m "style: gofumpt/goimports formatting"
```
