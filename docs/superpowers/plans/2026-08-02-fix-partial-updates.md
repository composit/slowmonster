# Fix Partial-Update Clobbering Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Stop `slowmo` CLI/sync updates from silently clearing ticket fields they omit, by sending the full current ticket with only the intended change applied.

**Architecture:** Three independent client-side fixes, no server/proto changes. `EditNotes` mutates the fetched proto message instead of hand-building a literal; `cloneTicketWithOrder` uses `proto.Clone`; `doPush` copies the server's `Order` (the one non-YAML-managed field) onto the file-derived update. Server `mergeTicket` semantics (full replace; anchors/timestamps ignored) are unchanged.

**Tech Stack:** Go 1.26, `google.golang.org/protobuf/proto` (already a dependency), existing fake clients (`TestTicketClient` in `slowmo/tickets/ticket_test.go`, `mockPushClient` in `slowmo/sync/push_test.go`).

**Working directory:** the `trees/fix-partial-updates` worktree. `just test [path]` = `go test -race`. Lint gates: golangci-lint with `wsl` (blank lines), `paralleltest` (`t.Parallel()` in every new test), `testpackage` (tests live in `package tickets_test` / `package sync_test` style — follow each file's existing declaration).

**Background (read before Task 1):** the server's `mergeTicket` (`internal/tickets/ticket.go`) unconditionally copies Description, Notes, Priority, Order, ParentID, ClosedAt, CompletedAt, StartTime, RecurrenceCount, RecurrenceUnit from the incoming update. Anything the client omits is cleared. Anchors and created/updated timestamps are server-owned and ignored, so sending them is harmless.

---

### Task 1: `EditNotes` sends the full fetched ticket

**Files:**
- Modify: `slowmo/tickets/notes.go` (~lines 31-41)
- Create: `slowmo/tickets/notes_test.go`

- [ ] **Step 1: Write the failing test**

Create `slowmo/tickets/notes_test.go` in `package tickets_test`. Model the fake-Interactor construction on the editor-driven tests in `slowmo/tickets/reorder_test.go` (the `testhelper` package's interactor with `SetEdits(expected, returned)` — `Edit` fails the call if the incoming content doesn't match `expected`, and returns `returned`). The fake client is the existing `TestTicketClient` from `ticket_test.go` (same package). Adjust constructor/helper names to what those files actually use — they are authoritative.

```go
package tickets_test

import (
	"testing"
	"time"

	"git.sr.ht/~mr_mattr/slowmonster/api"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/testhelper"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/tickets"
)

func TestEditNotesPreservesAllTicketFields(t *testing.T) {
	t.Parallel()

	completed := time.Date(2026, 7, 1, 12, 0, 0, 0, time.UTC).UnixNano()
	order := 3.5
	count := int64(2)
	unit := "week"

	src := &api.Ticket{
		Id:              "00000000-0000-0000-0000-0000aaaaaaaa",
		Description:     "Recurring chore",
		Notes:           "old notes",
		Priority:        int64Ptr(1),
		Order:           &order,
		CompletedAt:     &completed,
		RecurrenceCount: &count,
		RecurrenceUnit:  &unit,
	}

	c := &TestTicketClient{Tickets: []*api.Ticket{src}}
	u := testhelper.NewTestInteractor() // use the actual constructor from reorder_test.go
	u.SetEdits("old notes", "new notes")

	if err := tickets.EditNotes(t.Context(), c, u, src.GetId()); err != nil {
		t.Fatalf("EditNotes: %v", err)
	}

	if len(c.UpdatedTickets) != 1 {
		t.Fatalf("expected 1 update, got %d", len(c.UpdatedTickets))
	}

	got := c.UpdatedTickets[0]
	if got.GetNotes() != "new notes" {
		t.Errorf("Notes = %q, want %q", got.GetNotes(), "new notes")
	}

	if got.Order == nil || got.GetOrder() != order {
		t.Errorf("Order was not preserved: %v", got.Order)
	}

	if got.CompletedAt == nil || got.GetCompletedAt() != completed {
		t.Errorf("CompletedAt was not preserved: %v", got.CompletedAt)
	}

	if got.RecurrenceCount == nil || got.GetRecurrenceCount() != count {
		t.Errorf("RecurrenceCount was not preserved: %v", got.RecurrenceCount)
	}

	if got.RecurrenceUnit == nil || got.GetRecurrenceUnit() != unit {
		t.Errorf("RecurrenceUnit was not preserved: %v", got.RecurrenceUnit)
	}
}
```

If `findTicket` matches by short ID rather than full ID, pass whatever ID form the existing callers use (read `findTicket` in `slowmo/tickets/ticket.go`).

- [ ] **Step 2: Run test to verify it fails**

Run: `just test -run TestEditNotesPreservesAllTicketFields ./slowmo/tickets/...`
Expected: FAIL — Order/CompletedAt/Recurrence assertions fire (the current literal drops them).

- [ ] **Step 3: Implement**

In `slowmo/tickets/notes.go`, replace the literal-and-update block:

```go
	ticket.Notes = newNotes

	if _, err := c.UpdateTicket(ctx, ticket); err != nil {
		return fmt.Errorf("updating notes: %w", err)
	}
```

(deleting the whole `updated := &api.Ticket{...}` literal). Remove the `api` import if it becomes unused.

- [ ] **Step 4: Run tests to verify they pass**

Run: `just test ./slowmo/tickets/...`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add slowmo/tickets/notes.go slowmo/tickets/notes_test.go
git commit -m "fix: EditNotes sends the full ticket, preserving omitted fields"
```

---

### Task 2: `cloneTicketWithOrder` uses `proto.Clone`

**Files:**
- Modify: `slowmo/tickets/child_order.go` (`cloneTicketWithOrder`, ~line 331)
- Test: `slowmo/tickets/child_order_test.go`

- [ ] **Step 1: Write the failing test**

`cloneTicketWithOrder` is unexported; test through the exported `ApplyOrderUpdates` (child_order.go:307), which calls it for each changed item and sends via `UpdateTicket`. Read `ApplyOrderUpdates` and the `OrderItem` struct first to construct a minimal "one existing child whose order changed" input (the exact fields — ID/NewOrder/changed-detection — are defined in child_order.go; follow them). Append to `slowmo/tickets/child_order_test.go`:

```go
func TestApplyOrderUpdatesPreservesAllTicketFields(t *testing.T) {
	t.Parallel()

	completed := time.Date(2026, 7, 1, 12, 0, 0, 0, time.UTC).UnixNano()
	count := int64(1)
	unit := "day"

	child := &api.Ticket{
		Id:              "00000000-0000-0000-0000-0000bbbbbbbb",
		Description:     "Child",
		Notes:           "keep me",
		CompletedAt:     &completed,
		RecurrenceCount: &count,
		RecurrenceUnit:  &unit,
	}

	c := &TestTicketClient{}
	childByID := map[string]*api.Ticket{child.GetId(): child}
	results := []tickets.OrderItem{ /* one item for child.GetId() with a NewOrder that differs from child's current order — construct per the OrderItem definition */ }

	if err := tickets.ApplyOrderUpdates(t.Context(), c, results, childByID); err != nil {
		t.Fatalf("ApplyOrderUpdates: %v", err)
	}

	if len(c.UpdatedTickets) != 1 {
		t.Fatalf("expected 1 update, got %d", len(c.UpdatedTickets))
	}

	got := c.UpdatedTickets[0]
	if got.CompletedAt == nil || got.GetCompletedAt() != completed {
		t.Errorf("CompletedAt was not preserved: %v", got.CompletedAt)
	}

	if got.RecurrenceCount == nil || got.RecurrenceUnit == nil {
		t.Errorf("recurrence was not preserved: %v %v", got.RecurrenceCount, got.RecurrenceUnit)
	}

	if got.GetNotes() != "keep me" {
		t.Errorf("Notes = %q, want %q", got.GetNotes(), "keep me")
	}
}
```

Fill the `results` literal from the real `OrderItem` fields; add `api`/`time` imports as needed.

- [ ] **Step 2: Run test to verify it fails**

Run: `just test -run TestApplyOrderUpdatesPreservesAllTicketFields ./slowmo/tickets/...`
Expected: FAIL on the CompletedAt/recurrence assertions.

- [ ] **Step 3: Implement**

In `slowmo/tickets/child_order.go`, replace `cloneTicketWithOrder`:

```go
// cloneTicketWithOrder creates a new api.Ticket with all fields copied from
// the source and the Order field replaced with the given value.
func cloneTicketWithOrder(src *api.Ticket, order *float64) *api.Ticket {
	clone, ok := proto.Clone(src).(*api.Ticket)
	if !ok {
		// Unreachable: proto.Clone preserves the concrete message type.
		return src
	}

	clone.Order = order

	return clone
}
```

Add `"google.golang.org/protobuf/proto"` to the imports. (If golangci-lint accepts a direct type assertion here, `clone := proto.Clone(src).(*api.Ticket)` is also fine — use whichever passes `just lint`.)

- [ ] **Step 4: Run tests to verify they pass**

Run: `just test ./slowmo/tickets/...`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add slowmo/tickets/child_order.go slowmo/tickets/child_order_test.go
git commit -m "fix: clone full ticket when updating child order"
```

---

### Task 3: `doPush` preserves the server's `Order`

**Files:**
- Modify: `slowmo/sync/push.go` (`checkServerState` ~line 199, `doPush` ~lines 145-158)
- Test: `slowmo/sync/push_test.go`

- [ ] **Step 1: Write the failing test**

`push_test.go` has existing end-to-end push tests with `mockPushClient` and on-disk fixture helpers (temp data dir, `.state.json`, `ticket.slowmo.yaml`) — reuse those helpers; they are authoritative for setup. Add two tests:

1. `TestPushPreservesServerOrder`: server ticket (in `mockPushClient.tickets`) has `Order: &order` (e.g. 2.5); the on-disk YAML is a plain pull-written file for that ticket. After a successful push, assert `m.updated[0].Order` is non-nil and equals 2.5.
2. `TestPushStillClearsEmptiedFields` (guard): server ticket has `StartTime` set; the on-disk YAML has `start_time: ""`. After push, assert `m.updated[0].StartTime == nil` — deliberate clears must keep working. If an equivalent assertion already exists in the file, extending an existing test is fine; name and report it instead.

Follow the file's existing test structure (fixtures, `t.Parallel()`, helper names) — read a neighboring push test in full before writing.

- [ ] **Step 2: Run tests to verify the new order test fails**

Run: `just test -run 'TestPushPreservesServerOrder|TestPushStillClearsEmptiedFields' ./slowmo/sync/...`
Expected: `TestPushPreservesServerOrder` FAILS (Order is nil today); the clear-guard test PASSES.

- [ ] **Step 3: Implement**

In `slowmo/sync/push.go`:

1. Change `checkServerState` to also return the matched server ticket (it already finds it and currently discards it):

```go
func checkServerState(ctx context.Context, c PushClient, fullID, shortID string, state *State) (*api.Ticket, []*api.Ticket, error) {
	allTickets, err := c.GetTickets(ctx)
	if err != nil {
		return nil, nil, fmt.Errorf("fetching tickets: %w", err)
	}

	var serverTicket *api.Ticket

	for _, t := range allTickets {
		if t.GetId() == fullID {
			serverTicket = t

			break
		}
	}

	if serverTicket == nil {
		return nil, nil, fmt.Errorf("ticket %s %w", shortID, ErrTicketGone)
	}

	storedState, ok := state.Tickets[shortID]
	if ok && serverTicket.GetUpdatedAt() > storedState.UpdatedAt {
		return nil, nil, fmt.Errorf("ticket %s %w", shortID, ErrTicketConflict)
	}

	return serverTicket, allTickets, nil
}
```

2. In `doPush`, update the call site and copy the order after building the update:

```go
	serverTicket, allTickets, err := checkServerState(ctx, c, fullID, shortID, state)
	if err != nil {
		return err
	}
```

and after `updated.Notes = string(notesContent)`:

```go
	// Order is managed via the priorities page / reorder, not the YAML file;
	// carry the server's value so a push doesn't clear it.
	updated.Order = serverTicket.Order
```

3. Fix any other `checkServerState` callers the compiler flags (grep first; if another caller exists, ignore the new first return with `_`).

- [ ] **Step 4: Run tests to verify they pass**

Run: `just test ./slowmo/sync/...` then `just test` (full).
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add slowmo/sync/push.go slowmo/sync/push_test.go
git commit -m "fix: sync push preserves server-side ticket order"
```

---

### Task 4: Gates

- [ ] **Step 1: Run the full gates**

```bash
just format
just lint
just test
```

All clean; commit any format diffs as `style: gofumpt` if produced.

- [ ] **Step 2: Done** — no docs changes needed (behavior now matches what CLAUDE.md already implies).
