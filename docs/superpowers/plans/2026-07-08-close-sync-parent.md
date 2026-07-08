# Refresh Parent Ticket File After Child Push — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Make `slowmo sync push` regenerate the parent's `ticket.slowmo.yaml` after a non-root push, so a closed (or renamed) child is immediately reflected in the parent's `child_tickets` list without a full `pull`.

**Architecture:** Add a best-effort helper `refreshParentFile` to `slowmo/sync/push.go`, called from the existing `refreshAfterPush` when the pushed ticket has a parent. It reuses the already-fetched `refreshed` ticket set to rebuild the parent file from server state via the existing `MarshalFileTicket`. No Vim plugin change — the existing save→push autocmd propagates for free.

**Tech Stack:** Go, `slowmo/sync` package, `gopkg.in/yaml.v3`, standard `testing`.

---

## File Structure

- Modify: `slowmo/sync/push.go` — add `refreshParentFile`, call it from `refreshAfterPush`.
- Modify (test infra + tests): `slowmo/sync/push_test.go` — extend `mockPushClient.UpdateTicket` to reflect updates into `m.tickets`; add three tests.

No new files. The change is small and belongs alongside the existing push logic.

---

## Task 1: Parent refresh on non-root push

**Files:**
- Modify: `slowmo/sync/push.go` (add helper; edit `refreshAfterPush`, currently lines 244-298)
- Test: `slowmo/sync/push_test.go` (edit `mockPushClient.UpdateTicket` at lines 35-39; append tests)

Context you need:
- `refreshAfterPush` already re-fetches all tickets into `refreshed`, resolves the pushed ticket's `parent *api.Ticket` (nil for roots), rewrites the pushed ticket's own file, then calls `state.Save`.
- `MarshalFileTicket(t, children, times, amounts, loc, parent)` builds the YAML; `formatChildPaths` inside it **omits closed children**, so passing the parent's full child set (including a just-closed child) drops the closed one automatically.
- `tickets.FindChildren(all, parentID)` returns all children (open **and** closed) of a parent; `tickets.SortByOrder(children)` sorts in place.
- `indexByID(refreshed)` maps full ID → `*api.Ticket` (defined in `pull.go`, same package).
- The mock's `GetTickets` returns `m.tickets` verbatim, and `GetTimes`/`GetAmounts` return `nil`. For the close to be visible in the post-push re-fetch, `UpdateTicket` must write the update back into `m.tickets`.

- [ ] **Step 1: Make the mock reflect updates (test infrastructure)**

In `slowmo/sync/push_test.go`, replace the existing `UpdateTicket` (lines 35-39):

```go
func (m *mockPushClient) UpdateTicket(t *api.Ticket) error {
	m.updated = append(m.updated, t)

	for i, existing := range m.tickets {
		if existing.GetId() == t.GetId() {
			m.tickets[i] = t
		}
	}

	return nil
}
```

This keeps the existing `m.updated` recording (other tests rely on it) and additionally mirrors the pushed ticket into `m.tickets` so the post-push re-fetch sees the change. No other test calls `UpdateTicket`, so this is safe.

- [ ] **Step 2: Write the failing tests**

Append to `slowmo/sync/push_test.go`. These need `strings`, `os`, `time`, and `api` — `os`, `time`, `api` are already imported; add `"strings"` to the import block if not present.

```go
func TestPushClosedChildRefreshesParent(t *testing.T) {
	t.Parallel()

	baseDir := t.TempDir()

	parentID := "019632ab-0000-7000-8000-000000000001"
	childID := "019632ab-0000-7000-8000-000022316514"
	parentShort := ShortID(parentID) // "00000001"
	childShort := ShortID(childID)   // "22316514"

	parentDir := TicketDir(baseDir, parentShort)
	childDir := TicketDir(baseDir, parentShort, childShort)

	if err := os.MkdirAll(childDir, dirPerm); err != nil {
		t.Fatal(err)
	}

	childOrder := float64(1)
	parent := &api.Ticket{Id: parentID, Description: "parent"}
	child := &api.Ticket{Id: childID, Description: "child", ParentId: &parentID, Order: &childOrder}

	c := &mockPushClient{tickets: []*api.Ticket{parent, child}}

	// Parent file currently lists the (open) child.
	parentData, err := MarshalFileTicket(parent, []*api.Ticket{child}, nil, nil, time.UTC, nil)
	if err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(TicketYAMLPath(parentDir), parentData, filePerm); err != nil {
		t.Fatal(err)
	}

	// Child file being pushed, now closed.
	childYAML := "slowmo: true\ndescription: child\nclosed_at: NOW\nnotes: ./notes.slowmo.md\nchild_tickets: []\n"
	if err := os.WriteFile(TicketYAMLPath(childDir), []byte(childYAML), filePerm); err != nil {
		t.Fatal(err)
	}

	state := &State{Tickets: map[string]TicketState{
		parentShort: {FullID: parentID},
		childShort:  {FullID: childID},
	}}
	if err := state.Save(baseDir); err != nil {
		t.Fatal(err)
	}

	if err := Push(c, TicketYAMLPath(childDir), time.UTC, baseDir); err != nil {
		t.Fatalf("Push returned error: %v", err)
	}

	got, err := os.ReadFile(TicketYAMLPath(parentDir))
	if err != nil {
		t.Fatal(err)
	}

	if strings.Contains(string(got), childShort) {
		t.Errorf("parent file still lists closed child %s:\n%s", childShort, got)
	}
}

func TestPushRenamedChildRelabelsParent(t *testing.T) {
	t.Parallel()

	baseDir := t.TempDir()

	parentID := "019632ab-0000-7000-8000-000000000002"
	childID := "019632ab-0000-7000-8000-000033316514"
	parentShort := ShortID(parentID)
	childShort := ShortID(childID)

	parentDir := TicketDir(baseDir, parentShort)
	childDir := TicketDir(baseDir, parentShort, childShort)

	if err := os.MkdirAll(childDir, dirPerm); err != nil {
		t.Fatal(err)
	}

	childOrder := float64(1)
	parent := &api.Ticket{Id: parentID, Description: "parent"}
	child := &api.Ticket{Id: childID, Description: "old name", ParentId: &parentID, Order: &childOrder}

	c := &mockPushClient{tickets: []*api.Ticket{parent, child}}

	parentData, err := MarshalFileTicket(parent, []*api.Ticket{child}, nil, nil, time.UTC, nil)
	if err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(TicketYAMLPath(parentDir), parentData, filePerm); err != nil {
		t.Fatal(err)
	}

	childYAML := "slowmo: true\ndescription: new name\nnotes: ./notes.slowmo.md\nchild_tickets: []\n"
	if err := os.WriteFile(TicketYAMLPath(childDir), []byte(childYAML), filePerm); err != nil {
		t.Fatal(err)
	}

	state := &State{Tickets: map[string]TicketState{
		parentShort: {FullID: parentID},
		childShort:  {FullID: childID},
	}}
	if err := state.Save(baseDir); err != nil {
		t.Fatal(err)
	}

	if err := Push(c, TicketYAMLPath(childDir), time.UTC, baseDir); err != nil {
		t.Fatalf("Push returned error: %v", err)
	}

	got, err := os.ReadFile(TicketYAMLPath(parentDir))
	if err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(string(got), "new name") {
		t.Errorf("parent file did not pick up renamed child:\n%s", got)
	}
}

func TestPushRootTicketWritesNoParentFile(t *testing.T) {
	t.Parallel()

	baseDir := t.TempDir()

	rootID := "019632ab-0000-7000-8000-000000000009"
	rootShort := ShortID(rootID)
	rootDir := TicketDir(baseDir, rootShort)

	if err := os.MkdirAll(rootDir, dirPerm); err != nil {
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

	if err := Push(c, TicketYAMLPath(rootDir), time.UTC, baseDir); err != nil {
		t.Fatalf("Push returned error: %v", err)
	}

	if _, err := os.Stat(TicketYAMLPath(baseDir)); !os.IsNotExist(err) {
		t.Errorf("root push created a stray parent file at %s (err=%v)", TicketYAMLPath(baseDir), err)
	}
}
```

- [ ] **Step 3: Run the tests to verify they fail**

Run: `cd /home/matt/repos/slowmonster/trees/close-sync-parent && just test ./slowmo/sync/...`

Expected: `TestPushClosedChildRefreshesParent` FAILS ("parent file still lists closed child 22316514") and `TestPushRenamedChildRelabelsParent` FAILS ("did not pick up renamed child"), because `refreshAfterPush` does not touch the parent file yet. `TestPushRootTicketWritesNoParentFile` passes (no parent handling exists). This confirms the tests exercise the missing behavior.

- [ ] **Step 4: Implement `refreshParentFile` and wire it in**

In `slowmo/sync/push.go`, add this function (place it directly after `refreshAfterPush`):

```go
// refreshParentFile rewrites the parent ticket's ticket.slowmo.yaml from fresh
// server state so that a child just closed or renamed by this push is reflected
// in the parent's child_tickets list. It is best-effort: callers log failures
// rather than failing the child's push. parent must be the pushed ticket's
// parent (nil-checked defensively).
func refreshParentFile(
	c PushClient,
	ticketDir string,
	parent *api.Ticket,
	refreshed []*api.Ticket,
	state *State,
	loc *time.Location,
) error {
	if parent == nil {
		return nil
	}

	parentDir := filepath.Dir(ticketDir)
	parentYAML := TicketYAMLPath(parentDir)

	if _, err := os.Stat(parentYAML); err != nil {
		if os.IsNotExist(err) {
			return nil
		}

		return fmt.Errorf("stat parent ticket file: %w", err)
	}

	parentID := parent.GetId()

	siblings := tickets.FindChildren(refreshed, parentID)
	tickets.SortByOrder(siblings)

	parentTimes, err := c.GetTimes(&api.TimeQuery{TicketIds: []string{parentID}})
	if err != nil {
		return fmt.Errorf("re-fetching parent times: %w", err)
	}

	parentAmounts, err := c.GetAmounts(&api.AmountQuery{TicketIds: []string{parentID}})
	if err != nil {
		return fmt.Errorf("re-fetching parent amounts: %w", err)
	}

	var grandparent *api.Ticket
	if parent.ParentId != nil {
		grandparent = indexByID(refreshed)[parent.GetParentId()]
	}

	data, err := MarshalFileTicket(parent, siblings, parentTimes, parentAmounts, loc, grandparent)
	if err != nil {
		return fmt.Errorf("marshaling parent ticket: %w", err)
	}

	if err := os.WriteFile(parentYAML, data, filePerm); err != nil {
		return fmt.Errorf("rewriting parent ticket file: %w", err)
	}

	state.SetTicket(ShortID(parentID), parentID, parent.GetUpdatedAt())

	return nil
}
```

Then wire it into `refreshAfterPush`. The current tail of that function is:

```go
	if err := writeNewChildFiles(ticketDir, refreshedTicket, children, state, loc); err != nil {
		return err
	}

	state.SetTicket(shortID, fullID, refreshedTicket.GetUpdatedAt())

	if err := state.Save(baseDir); err != nil {
		return fmt.Errorf("saving state: %w", err)
	}

	return nil
}
```

Insert the parent refresh between `writeNewChildFiles` and the pushed ticket's `state.SetTicket`, so the shared `state.Save` below persists the parent's state update too:

```go
	if err := writeNewChildFiles(ticketDir, refreshedTicket, children, state, loc); err != nil {
		return err
	}

	// A non-root push may have closed or renamed a child; regenerate the parent
	// file so its child_tickets list reflects the change. Best-effort: a stale
	// parent is only the pre-existing behavior, so never fail the child's push.
	if parent != nil {
		if perr := refreshParentFile(c, ticketDir, parent, refreshed, state, loc); perr != nil {
			slog.Warn("failed to refresh parent ticket file after push",
				"parent", ShortID(parent.GetId()), "error", perr)
		}
	}

	state.SetTicket(shortID, fullID, refreshedTicket.GetUpdatedAt())

	if err := state.Save(baseDir); err != nil {
		return fmt.Errorf("saving state: %w", err)
	}

	return nil
}
```

Note: `parent` is the local variable already declared earlier in `refreshAfterPush` (lines 261-264). No new imports are needed — `os`, `filepath`, `fmt`, `slog`, `time`, `api`, and the `tickets` package are all already imported in `push.go`, and `indexByID` is in the same package.

- [ ] **Step 5: Run the tests to verify they pass**

Run: `cd /home/matt/repos/slowmonster/trees/close-sync-parent && just test ./slowmo/sync/...`

Expected: PASS, including the three new tests and the existing `TestPushChildChangesClosedChildNotResurrected` and priorities tests.

- [ ] **Step 6: Run the full test suite and linters**

Run: `cd /home/matt/repos/slowmonster/trees/close-sync-parent && just test && just lint`

Expected: `just test` (`go test -race ./...`) PASSES. `just lint` (golangci-lint + nilaway) reports no new findings. If nilaway flags a possible nil deref on `parent`, confirm the `if parent == nil { return nil }` guard is present at the top of `refreshParentFile`.

- [ ] **Step 7: Commit**

```bash
cd /home/matt/repos/slowmonster/trees/close-sync-parent
git add slowmo/sync/push.go slowmo/sync/push_test.go
git commit -m "slowmo/sync: refresh parent ticket file after child push

Closing or renaming a child by editing its ticket.slowmo.yaml pushed the
child but left the parent's child_tickets list stale until a full pull.
refreshAfterPush now regenerates the parent file from fresh server state on
any non-root push, so closed children are dropped and renamed children
relabeled immediately. Best-effort: a parent-refresh failure never fails the
child's push.

🤖 Generated with [Claude Code](https://claude.com/claude-code)

Co-Authored-By: Claude Code <noreply@anthropic.com>"
```

---

## Self-Review

**Spec coverage:**
- "Regenerate parent on non-root push" → Task 1, Step 4 (`parent != nil` guard + `refreshParentFile`). ✓
- "Closed child omitted" → `TestPushClosedChildRefreshesParent`. ✓
- "Renamed child relabeled" → `TestPushRenamedChildRelabelsParent`. ✓
- "Root push unaffected" → `TestPushRootTicketWritesNoParentFile`. ✓
- "Best-effort, don't fail the child push" → call site logs `slog.Warn`, does not return the error. ✓
- "No `ctx` param, match package style" → helper signature omits `ctx`. ✓
- "Grandparent resolved for parent's own `parent:` field" → Step 4 `grandparent` lookup. ✓
- "Re-record parent state" → `state.SetTicket(ShortID(parentID), ...)` before shared `state.Save`. ✓
- Verification commands (`just test`, `just lint`) → Step 6. ✓

**Placeholder scan:** No TBD/TODO/"handle errors appropriately"; every code step shows complete code. ✓

**Type consistency:** `refreshParentFile(c, ticketDir, parent, refreshed, state, loc)` signature matches its single call site. `TicketState{FullID: ...}`, `State{Tickets: ...}`, `MarshalFileTicket(t, children, times, amounts, loc, parent)`, `tickets.FindChildren`, `tickets.SortByOrder`, `indexByID`, `ShortID`, `TicketDir`, `TicketYAMLPath`, `state.Save`, `state.SetTicket` all match the current source. ✓
