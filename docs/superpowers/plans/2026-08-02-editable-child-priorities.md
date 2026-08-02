# Editable Child Priorities Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Make the `p<N>` segment in `child_tickets` entries live on push — settable on new-child plain-text lines and editable (including clearable) on existing-child path lines.

**Architecture:** Two parse helpers in `slowmo/sync/paths.go` extract the optional priority from each entry form. `buildChildEntries` (`slowmo/sync/push.go`) collects desired priorities per child full ID; a per-child staleness guard drops changes for children updated server-side since the last pull; `ApplyOrderUpdates` (`slowmo/tickets/child_order.go`) sends one combined `UpdateTicket` when order or priority changed. A latent bug in `cloneTicketWithOrder` (drops `CompletedAt`/`RecurrenceCount`/`RecurrenceUnit`, which server-side `mergeTicket` then wipes) is fixed first since priority updates ride the same path.

**Tech Stack:** Go, `just` recipes (`just test`, `just lint`, `just format`), spec at `docs/superpowers/specs/2026-08-02-editable-child-priorities-design.md`.

**Worktree:** `/home/matt/repos/slowmonster/trees/editable-child-priorities` (branch `editable-child-priorities`). All paths below are relative to it.

**Repo conventions that will bite you if ignored:**
- Every function takes `ctx context.Context` first when it does anything context-worthy; use `slog.WarnContext(ctx, ...)`, never `log` or `fmt.Print`.
- Lint gates are strict (`wsl` wants blank lines after blocks/before `continue`, `paralleltest` wants `t.Parallel()` in every test and subtest, `gocritic` flags unnamed multi-returns — copy the `//nolint` styles shown below exactly).
- `slowmo/sync` tests are internal (`package sync //nolint:testpackage // tests need access to package internals`); `slowmo/tickets` tests are external (`package tickets_test`).
- Run `just format` before every commit; run `just lint` at least in Tasks 4 and 5 (it lints the whole repo and takes a while).

---

### Task 1: Entry priority parse helpers

**Files:**
- Modify: `slowmo/sync/paths.go` (append after `ChildPath`, around line 175)
- Test: `slowmo/sync/paths_test.go` (append)

- [ ] **Step 1: Write the failing tests**

Append to `slowmo/sync/paths_test.go` (note: internal test package, already declared at top of file):

```go
func TestParseNewChildEntry(t *testing.T) {
	t.Parallel()

	two := int64(2)
	ninetyNine := int64(99)

	tests := []struct {
		name         string
		entry        string
		wantDesc     string
		wantPriority *int64
	}{
		{name: "no prefix", entry: "buy milk", wantDesc: "buy milk", wantPriority: nil},
		{name: "priority prefix", entry: "p2 - write the report", wantDesc: "write the report", wantPriority: &two},
		{name: "large priority", entry: "p99 - someday", wantDesc: "someday", wantPriority: &ninetyNine},
		{name: "p without number", entry: "p - not a priority", wantDesc: "p - not a priority", wantPriority: nil},
		{name: "p without separator", entry: "p2- tight", wantDesc: "p2- tight", wantPriority: nil},
		{name: "prefix only mid-string ignored", entry: "fix p2 - handling", wantDesc: "fix p2 - handling", wantPriority: nil},
		{name: "empty description after prefix", entry: "p3 - ", wantDesc: "", wantPriority: func() *int64 { n := int64(3); return &n }()},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			desc, priority := ParseNewChildEntry(tt.entry)

			if desc != tt.wantDesc {
				t.Errorf("desc: got %q, want %q", desc, tt.wantDesc)
			}

			assertInt64Ptr(t, priority, tt.wantPriority)
		})
	}
}

func TestChildEntryPriority(t *testing.T) {
	t.Parallel()

	one := int64(1)

	tests := []struct {
		name         string
		entry        string
		wantPriority *int64
	}{
		{name: "with priority", entry: "./1a2b3c4d/ticket.slowmo.yaml - p1 - clean up resume", wantPriority: &one},
		{name: "without priority", entry: "./1a2b3c4d/ticket.slowmo.yaml - clean up resume", wantPriority: nil},
		{name: "bare path", entry: "./1a2b3c4d/ticket.slowmo.yaml", wantPriority: nil},
		{name: "p later in description ignored", entry: "./1a2b3c4d/ticket.slowmo.yaml - fix - p3 - handling", wantPriority: nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assertInt64Ptr(t, ChildEntryPriority(tt.entry), tt.wantPriority)
		})
	}
}

// assertInt64Ptr fails the test when got and want differ as nullable int64s.
func assertInt64Ptr(t *testing.T, got, want *int64) {
	t.Helper()

	switch {
	case want == nil && got != nil:
		t.Errorf("priority: got %d, want nil", *got)
	case want != nil && got == nil:
		t.Errorf("priority: got nil, want %d", *want)
	case want != nil && got != nil && *got != *want:
		t.Errorf("priority: got %d, want %d", *got, *want)
	}
}
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test ./slowmo/sync/ -run 'TestParseNewChildEntry|TestChildEntryPriority' -v`
Expected: compile error — `undefined: ParseNewChildEntry` / `undefined: ChildEntryPriority`

- [ ] **Step 3: Implement the helpers**

Append to `slowmo/sync/paths.go` (after the `ChildPath` function; add `"regexp"` and `"strconv"` to the imports — `"strings"` and `"fmt"` are already imported):

```go
// childEntryPriorityRe matches the "p<N> - " priority prefix used by
// child_tickets entries, both on plain-text new-child lines and after the
// path segment of existing-child lines.
var childEntryPriorityRe = regexp.MustCompile(`^p(\d+) - `)

// ParseNewChildEntry splits an optional "p<N> - " priority prefix off a
// plain-text child_tickets entry (a new child to create). It returns the
// description and the priority, or the whole entry and nil when no prefix is
// present. A description that genuinely starts with "p2 - " is
// indistinguishable from the priority syntax and is parsed as one (accepted
// edge case; see the 2026-08-02 design spec).
//
//nolint:gocritic // unnamedResult: (description, priority) result types are self-evident
func ParseNewChildEntry(entry string) (string, *int64) {
	m := childEntryPriorityRe.FindStringSubmatch(entry)
	if m == nil {
		return entry, nil
	}

	n, err := strconv.ParseInt(m[1], 10, 64)
	if err != nil {
		return entry, nil
	}

	return entry[len(m[0]):], &n
}

// ChildEntryPriority extracts the optional p<N> segment from a path-format
// child_tickets entry ("./<id>/ticket.slowmo.yaml[ - p<N>] - <description>").
// It returns nil when the segment is absent, which on push means the child's
// priority should be cleared.
func ChildEntryPriority(entry string) *int64 {
	_, rest, found := strings.Cut(entry, " - ")
	if !found {
		return nil
	}

	_, priority := ParseNewChildEntry(rest)

	return priority
}
```

- [ ] **Step 4: Run tests to verify they pass**

Run: `go test ./slowmo/sync/ -run 'TestParseNewChildEntry|TestChildEntryPriority' -v`
Expected: PASS (all subtests)

- [ ] **Step 5: Format and commit**

```bash
just format
git add slowmo/sync/paths.go slowmo/sync/paths_test.go
git commit -m "feat(sync): parse optional p<N> priority segment from child_tickets entries"
```

---

### Task 2: Fix cloneTicketWithOrder dropping CompletedAt and recurrence fields

Server-side `mergeTicket` (`internal/tickets/ticket.go:451`) overwrites every merged field unconditionally, so any field the clone omits is wiped on the server by an order update. `cloneTicketWithOrder` currently omits `CompletedAt`, `RecurrenceCount`, and `RecurrenceUnit`.

**Files:**
- Modify: `slowmo/tickets/child_order.go` (the `cloneTicketWithOrder` function at the bottom of the file, ~line 329)
- Test: `slowmo/tickets/child_order_test.go` (append)

- [ ] **Step 1: Write the failing test**

Append to `slowmo/tickets/child_order_test.go` (external test package `tickets_test`; it can reuse `TestTicketClient` from `ticket_test.go`, same package). Add imports if missing: `"context"` is likely present; `"git.sr.ht/~mr_mattr/slowmonster/api"` and `tickets "git.sr.ht/~mr_mattr/slowmonster/slowmo/tickets"` — check the file's existing import block and match it.

```go
// TestApplyOrderUpdatesPreservesServerOwnedFields guards against the clone in
// the order-update path dropping fields: server-side mergeTicket overwrites
// every merged field unconditionally, so an omitted CompletedAt or recurrence
// field is silently wiped by an order update.
func TestApplyOrderUpdatesPreservesServerOwnedFields(t *testing.T) {
	t.Parallel()

	childID := "019632ab-0000-7000-8000-000022316514"
	oldOrder := float64(5)
	completedAt := int64(1700000000)
	recurrenceCount := int64(2)
	recurrenceUnit := "weeks"

	child := &api.Ticket{
		Id:              childID,
		Description:     "recurring child",
		Order:           &oldOrder,
		CompletedAt:     &completedAt,
		RecurrenceCount: &recurrenceCount,
		RecurrenceUnit:  &recurrenceUnit,
	}

	c := &TestTicketClient{}

	results := []tickets.OrderItem{
		{ID: childID, ExistingOrder: &oldOrder, NewOrder: 1, Changed: true},
	}

	err := tickets.ApplyOrderUpdates(t.Context(), c, results, map[string]*api.Ticket{childID: child})
	if err != nil {
		t.Fatalf("ApplyOrderUpdates: %v", err)
	}

	if len(c.UpdatedTickets) != 1 {
		t.Fatalf("got %d updates, want 1", len(c.UpdatedTickets))
	}

	got := c.UpdatedTickets[0]

	if got.CompletedAt == nil || *got.CompletedAt != completedAt {
		t.Errorf("CompletedAt dropped: got %v, want %d", got.CompletedAt, completedAt)
	}

	if got.RecurrenceCount == nil || *got.RecurrenceCount != recurrenceCount {
		t.Errorf("RecurrenceCount dropped: got %v, want %d", got.RecurrenceCount, recurrenceCount)
	}

	if got.RecurrenceUnit == nil || *got.RecurrenceUnit != recurrenceUnit {
		t.Errorf("RecurrenceUnit dropped: got %v, want %q", got.RecurrenceUnit, recurrenceUnit)
	}
}
```

Note: this test calls `ApplyOrderUpdates` with its **current** four-argument signature. Task 3 changes the signature and updates this call site (shown there).

- [ ] **Step 2: Run test to verify it fails**

Run: `go test ./slowmo/tickets/ -run TestApplyOrderUpdatesPreservesServerOwnedFields -v`
Expected: FAIL with "CompletedAt dropped", "RecurrenceCount dropped", "RecurrenceUnit dropped"

- [ ] **Step 3: Fix the clone**

In `slowmo/tickets/child_order.go`, replace the whole `cloneTicketWithOrder` function with:

```go
// cloneTicketWithOrder creates a new api.Ticket with all fields copied from
// the source and the Order field replaced with the given value. Every
// updatable field must be carried: server-side mergeTicket overwrites merged
// fields unconditionally, so an omitted field is wiped by the update.
func cloneTicketWithOrder(src *api.Ticket, order *float64) *api.Ticket {
	return &api.Ticket{
		Id:              src.GetId(),
		Description:     src.GetDescription(),
		Notes:           src.GetNotes(),
		Priority:        src.Priority,
		ParentId:        src.ParentId,
		ClosedAt:        src.ClosedAt,
		CompletedAt:     src.CompletedAt,
		StartTime:       src.StartTime,
		RecurrenceCount: src.RecurrenceCount,
		RecurrenceUnit:  src.RecurrenceUnit,
		Order:           order,
	}
}
```

- [ ] **Step 4: Run tests to verify they pass**

Run: `go test ./slowmo/tickets/ ./slowmo/sync/`
Expected: PASS (both packages — sync exercises the same path via pushChildChanges)

- [ ] **Step 5: Format and commit**

```bash
just format
git add slowmo/tickets/child_order.go slowmo/tickets/child_order_test.go
git commit -m "fix(tickets): carry CompletedAt and recurrence fields through child-order updates"
```

---

### Task 3: ApplyOrderUpdates sends combined order+priority updates

**Files:**
- Modify: `slowmo/tickets/child_order.go` (`ApplyOrderUpdates`, ~line 305)
- Modify: `slowmo/sync/push.go:483` (call site — pass `nil` for now; Task 4 wires the real map)
- Modify: `slowmo/tickets/child_order_test.go` (update Task 2's call site; add new tests)
- Test: `slowmo/tickets/child_order_test.go`

- [ ] **Step 1: Write the failing tests**

Append to `slowmo/tickets/child_order_test.go`:

```go
func TestApplyOrderUpdatesPriorityOnlyChange(t *testing.T) {
	t.Parallel()

	childID := "019632ab-0000-7000-8000-000022316514"
	order := float64(1)
	oldPriority := int64(3)
	newPriority := int64(1)

	child := &api.Ticket{Id: childID, Description: "child", Order: &order, Priority: &oldPriority}
	c := &TestTicketClient{}

	// Order unchanged (Changed: false); only the priority differs.
	results := []tickets.OrderItem{
		{ID: childID, ExistingOrder: &order, NewOrder: order, Changed: false},
	}
	priorities := map[string]*int64{childID: &newPriority}

	err := tickets.ApplyOrderUpdates(t.Context(), c, results, map[string]*api.Ticket{childID: child}, priorities)
	if err != nil {
		t.Fatalf("ApplyOrderUpdates: %v", err)
	}

	if len(c.UpdatedTickets) != 1 {
		t.Fatalf("got %d updates, want 1", len(c.UpdatedTickets))
	}

	got := c.UpdatedTickets[0]

	if got.Priority == nil || *got.Priority != newPriority {
		t.Errorf("Priority: got %v, want %d", got.Priority, newPriority)
	}

	if got.Order == nil || *got.Order != order {
		t.Errorf("Order must be preserved on a priority-only change: got %v, want %g", got.Order, order)
	}
}

func TestApplyOrderUpdatesClearsPriority(t *testing.T) {
	t.Parallel()

	childID := "019632ab-0000-7000-8000-000022316514"
	order := float64(1)
	oldPriority := int64(3)

	child := &api.Ticket{Id: childID, Description: "child", Order: &order, Priority: &oldPriority}
	c := &TestTicketClient{}

	results := []tickets.OrderItem{
		{ID: childID, ExistingOrder: &order, NewOrder: order, Changed: false},
	}

	// Present in the map with a nil value = the entry's p<N> segment was
	// deleted = clear the priority.
	priorities := map[string]*int64{childID: nil}

	err := tickets.ApplyOrderUpdates(t.Context(), c, results, map[string]*api.Ticket{childID: child}, priorities)
	if err != nil {
		t.Fatalf("ApplyOrderUpdates: %v", err)
	}

	if len(c.UpdatedTickets) != 1 {
		t.Fatalf("got %d updates, want 1", len(c.UpdatedTickets))
	}

	if got := c.UpdatedTickets[0]; got.Priority != nil {
		t.Errorf("Priority: got %d, want nil (cleared)", *got.Priority)
	}
}

func TestApplyOrderUpdatesNoRPCWhenNothingChanged(t *testing.T) {
	t.Parallel()

	childID := "019632ab-0000-7000-8000-000022316514"
	order := float64(1)
	priority := int64(3)
	samePriority := int64(3)

	child := &api.Ticket{Id: childID, Description: "child", Order: &order, Priority: &priority}
	c := &TestTicketClient{}

	results := []tickets.OrderItem{
		{ID: childID, ExistingOrder: &order, NewOrder: order, Changed: false},
	}
	priorities := map[string]*int64{childID: &samePriority}

	err := tickets.ApplyOrderUpdates(t.Context(), c, results, map[string]*api.Ticket{childID: child}, priorities)
	if err != nil {
		t.Fatalf("ApplyOrderUpdates: %v", err)
	}

	if len(c.UpdatedTickets) != 0 {
		t.Errorf("got %d updates, want 0 (order and priority both unchanged)", len(c.UpdatedTickets))
	}
}

func TestApplyOrderUpdatesCombinesOrderAndPriorityInOneRPC(t *testing.T) {
	t.Parallel()

	childID := "019632ab-0000-7000-8000-000022316514"
	oldOrder := float64(5)
	newPriority := int64(1)

	child := &api.Ticket{Id: childID, Description: "child", Order: &oldOrder}
	c := &TestTicketClient{}

	results := []tickets.OrderItem{
		{ID: childID, ExistingOrder: &oldOrder, NewOrder: 1, Changed: true},
	}
	priorities := map[string]*int64{childID: &newPriority}

	err := tickets.ApplyOrderUpdates(t.Context(), c, results, map[string]*api.Ticket{childID: child}, priorities)
	if err != nil {
		t.Fatalf("ApplyOrderUpdates: %v", err)
	}

	if len(c.UpdatedTickets) != 1 {
		t.Fatalf("got %d updates, want exactly 1 combined update", len(c.UpdatedTickets))
	}

	got := c.UpdatedTickets[0]

	if got.Order == nil || *got.Order != 1 {
		t.Errorf("Order: got %v, want 1", got.Order)
	}

	if got.Priority == nil || *got.Priority != newPriority {
		t.Errorf("Priority: got %v, want %d", got.Priority, newPriority)
	}
}

func TestApplyOrderUpdatesUnlistedChildPriorityUntouched(t *testing.T) {
	t.Parallel()

	childID := "019632ab-0000-7000-8000-000022316514"
	oldOrder := float64(5)
	priority := int64(3)

	child := &api.Ticket{Id: childID, Description: "child", Order: &oldOrder, Priority: &priority}
	c := &TestTicketClient{}

	// Order changes but the child has no entry in the priorities map (e.g.
	// its whole line was deleted, or the caller passed nil): priority must
	// ride through unchanged.
	results := []tickets.OrderItem{
		{ID: childID, ExistingOrder: &oldOrder, NewOrder: 1, Changed: true},
	}

	err := tickets.ApplyOrderUpdates(t.Context(), c, results, map[string]*api.Ticket{childID: child}, nil)
	if err != nil {
		t.Fatalf("ApplyOrderUpdates: %v", err)
	}

	if len(c.UpdatedTickets) != 1 {
		t.Fatalf("got %d updates, want 1", len(c.UpdatedTickets))
	}

	if got := c.UpdatedTickets[0]; got.Priority == nil || *got.Priority != priority {
		t.Errorf("Priority must be untouched for unlisted children: got %v, want %d", got.Priority, priority)
	}
}
```

Also update Task 2's test call site to the new signature — in `TestApplyOrderUpdatesPreservesServerOwnedFields` change:

```go
	err := tickets.ApplyOrderUpdates(t.Context(), c, results, map[string]*api.Ticket{childID: child}, nil)
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test ./slowmo/tickets/ -run TestApplyOrderUpdates -v`
Expected: compile error — too many arguments to `ApplyOrderUpdates`

- [ ] **Step 3: Implement the new signature**

In `slowmo/tickets/child_order.go`, replace the whole `ApplyOrderUpdates` function with:

```go
// ApplyOrderUpdates sends one combined update per existing child whose order
// or priority changed. priorities maps a child's full ID to its desired
// priority parsed from the parent file's child_tickets entry; a nil value
// clears the priority, and an absent key means the entry carried no opinion
// (leave the server value alone). Passing a nil map applies order changes
// only.
func ApplyOrderUpdates(ctx context.Context, c client.TicketClient, results []OrderItem, childByID map[string]*api.Ticket, priorities map[string]*int64) error {
	for _, r := range results {
		if r.ID == "" {
			continue
		}

		child, ok := childByID[r.ID]
		if !ok {
			continue
		}

		desired, listed := priorities[r.ID]
		priorityChanged := listed && !int64PtrEqual(desired, child.Priority)

		if !r.Changed && !priorityChanged {
			continue
		}

		order := child.Order

		if r.Changed {
			o := r.NewOrder
			order = &o
		}

		update := cloneTicketWithOrder(child, order)
		if priorityChanged {
			update.Priority = desired
		}

		if _, err := c.UpdateTicket(ctx, update); err != nil {
			return fmt.Errorf("updating ticket %s: %w", r.ID, err)
		}
	}

	return nil
}

// int64PtrEqual reports whether two nullable int64s hold the same value.
func int64PtrEqual(a, b *int64) bool {
	if a == nil || b == nil {
		return a == b
	}

	return *a == *b
}
```

Update the call site in `slowmo/sync/push.go` (currently line 483) to keep the build green — Task 4 replaces the `nil` with the real map:

```go
	if err := tickets.ApplyOrderUpdates(ctx, c, results, childByID, nil); err != nil {
		return fmt.Errorf("updating child order: %w", err)
	}
```

- [ ] **Step 4: Run tests to verify they pass**

Run: `go test ./slowmo/tickets/ ./slowmo/sync/`
Expected: PASS (both packages)

- [ ] **Step 5: Format and commit**

```bash
just format
git add slowmo/tickets/child_order.go slowmo/tickets/child_order_test.go slowmo/sync/push.go
git commit -m "feat(tickets): apply desired child priorities in combined order updates"
```

---

### Task 4: Wire priorities through push — parse, staleness guard, create-with-priority

**Files:**
- Modify: `slowmo/sync/push.go` (`pushChildChanges` ~line 461, `buildChildEntries` ~line 516)
- Test: `slowmo/sync/push_test.go` (append; internal package, reuses `mockPushClient`)

- [ ] **Step 1: Write the failing tests**

Append to `slowmo/sync/push_test.go`:

```go
// TestPushChildChangesCreatesChildWithPriority: a plain-text entry with a
// "p<N> - " prefix creates the child with that priority and the prefix
// stripped from the description.
func TestPushChildChangesCreatesChildWithPriority(t *testing.T) {
	t.Parallel()

	parentID := "019632ab-0000-7000-8000-000000000001"

	allTickets := []*api.Ticket{{Id: parentID, Description: "parent"}}
	state := &State{Tickets: map[string]TicketState{}}

	ft := &FileTicket{
		ChildTickets: []string{
			"p2 - write the quarterly report",
			"buy milk",
		},
	}

	c := &mockPushClient{tickets: allTickets}

	if err := pushChildChanges(t.Context(), c, ft, parentID, allTickets, state, time.UTC); err != nil {
		t.Fatalf("pushChildChanges: %v", err)
	}

	if len(c.created) != 2 {
		t.Fatalf("got %d created tickets, want 2", len(c.created))
	}

	first := c.created[0]
	if first.GetDescription() != "write the quarterly report" {
		t.Errorf("description: got %q, want %q (prefix stripped)", first.GetDescription(), "write the quarterly report")
	}

	if first.Priority == nil || *first.Priority != 2 {
		t.Errorf("priority: got %v, want 2", first.Priority)
	}

	second := c.created[1]
	if second.GetDescription() != "buy milk" {
		t.Errorf("description: got %q, want %q", second.GetDescription(), "buy milk")
	}

	if second.Priority != nil {
		t.Errorf("priority: got %d, want nil", *second.Priority)
	}
}

// TestPushChildChangesUpdatesExistingChildPriority: editing the p<N> segment
// of a path-format entry updates that child's priority on the server.
func TestPushChildChangesUpdatesExistingChildPriority(t *testing.T) {
	t.Parallel()

	parentID := "019632ab-0000-7000-8000-000000000001"
	childID := "019632ab-0000-7000-8000-000022316514" // short ID 22316514

	order := float64(1)
	oldPriority := int64(3)
	updatedAt := int64(100)

	allTickets := []*api.Ticket{
		{Id: parentID, Description: "parent"},
		{Id: childID, Description: "open child", ParentId: &parentID, Order: &order, Priority: &oldPriority, UpdatedAt: updatedAt},
	}

	state := &State{Tickets: map[string]TicketState{
		"22316514": {FullID: childID, UpdatedAt: updatedAt},
	}}

	ft := &FileTicket{
		ChildTickets: []string{
			"./22316514/ticket.slowmo.yaml - p1 - open child",
		},
	}

	c := &mockPushClient{tickets: allTickets}

	if err := pushChildChanges(t.Context(), c, ft, parentID, allTickets, state, time.UTC); err != nil {
		t.Fatalf("pushChildChanges: %v", err)
	}

	if len(c.updated) != 1 {
		t.Fatalf("got %d updates, want 1", len(c.updated))
	}

	if got := c.updated[0]; got.Priority == nil || *got.Priority != 1 {
		t.Errorf("priority: got %v, want 1", got.Priority)
	}
}

// TestPushChildChangesClearsPriorityWhenSegmentRemoved: a path entry present
// without a p<N> segment clears the child's priority.
func TestPushChildChangesClearsPriorityWhenSegmentRemoved(t *testing.T) {
	t.Parallel()

	parentID := "019632ab-0000-7000-8000-000000000001"
	childID := "019632ab-0000-7000-8000-000022316514"

	order := float64(1)
	oldPriority := int64(3)
	updatedAt := int64(100)

	allTickets := []*api.Ticket{
		{Id: parentID, Description: "parent"},
		{Id: childID, Description: "open child", ParentId: &parentID, Order: &order, Priority: &oldPriority, UpdatedAt: updatedAt},
	}

	state := &State{Tickets: map[string]TicketState{
		"22316514": {FullID: childID, UpdatedAt: updatedAt},
	}}

	ft := &FileTicket{
		ChildTickets: []string{
			"./22316514/ticket.slowmo.yaml - open child",
		},
	}

	c := &mockPushClient{tickets: allTickets}

	if err := pushChildChanges(t.Context(), c, ft, parentID, allTickets, state, time.UTC); err != nil {
		t.Fatalf("pushChildChanges: %v", err)
	}

	if len(c.updated) != 1 {
		t.Fatalf("got %d updates, want 1", len(c.updated))
	}

	if got := c.updated[0]; got.Priority != nil {
		t.Errorf("priority: got %d, want nil (cleared)", *got.Priority)
	}
}

// TestPushChildChangesRoundTripIsNoOp: pushing entries exactly as marshaled
// (path - p<N> - description, in server order) sends no child RPCs at all.
func TestPushChildChangesRoundTripIsNoOp(t *testing.T) {
	t.Parallel()

	parentID := "019632ab-0000-7000-8000-000000000001"
	childID := "019632ab-0000-7000-8000-000022316514"

	order := float64(1)
	priority := int64(3)
	updatedAt := int64(100)

	allTickets := []*api.Ticket{
		{Id: parentID, Description: "parent"},
		{Id: childID, Description: "open child", ParentId: &parentID, Order: &order, Priority: &priority, UpdatedAt: updatedAt},
	}

	state := &State{Tickets: map[string]TicketState{
		"22316514": {FullID: childID, UpdatedAt: updatedAt},
	}}

	ft := &FileTicket{
		ChildTickets: []string{
			"./22316514/ticket.slowmo.yaml - p3 - open child",
		},
	}

	c := &mockPushClient{tickets: allTickets}

	if err := pushChildChanges(t.Context(), c, ft, parentID, allTickets, state, time.UTC); err != nil {
		t.Fatalf("pushChildChanges: %v", err)
	}

	if len(c.updated) != 0 || len(c.created) != 0 {
		t.Errorf("round-trip must be a no-op: %d updates, %d creates", len(c.updated), len(c.created))
	}
}

// TestPushChildChangesSkipsStalePriority: when the child moved on the server
// since the last pull, its priority change is skipped (the stale parent file
// must not revert a priority set via the child file, priorities.md, or MCP).
func TestPushChildChangesSkipsStalePriority(t *testing.T) {
	t.Parallel()

	parentID := "019632ab-0000-7000-8000-000000000001"
	childID := "019632ab-0000-7000-8000-000022316514"

	order := float64(1)
	serverPriority := int64(5)

	allTickets := []*api.Ticket{
		{Id: parentID, Description: "parent"},
		// Server updated_at (200) is newer than the state's record (100).
		{Id: childID, Description: "open child", ParentId: &parentID, Order: &order, Priority: &serverPriority, UpdatedAt: 200},
	}

	state := &State{Tickets: map[string]TicketState{
		"22316514": {FullID: childID, UpdatedAt: 100},
	}}

	ft := &FileTicket{
		ChildTickets: []string{
			"./22316514/ticket.slowmo.yaml - p1 - open child",
		},
	}

	c := &mockPushClient{tickets: allTickets}

	if err := pushChildChanges(t.Context(), c, ft, parentID, allTickets, state, time.UTC); err != nil {
		t.Fatalf("pushChildChanges: %v", err)
	}

	if len(c.updated) != 0 {
		t.Errorf("stale child priority must be skipped, got %d updates: %+v", len(c.updated), c.updated)
	}
}
```

Note on `UpdatedAt`: `api.Ticket.UpdatedAt` is a plain `int64` (verified in `api/ticket.pb.go:34`), so the composite literals above assign it directly.

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test ./slowmo/sync/ -run TestPushChildChanges -v`
Expected: FAIL — `TestPushChildChangesCreatesChildWithPriority` (description keeps prefix, nil priority), `TestPushChildChangesUpdatesExistingChildPriority` / `...ClearsPriority...` (0 updates), `...SkipsStalePriority` may pass vacuously; `...RoundTripIsNoOp` should pass already. The existing `TestPushChildChangesClosedChildNotResurrected` must still pass.

- [ ] **Step 3: Implement the wiring**

In `slowmo/sync/push.go`:

**(a)** Replace `buildChildEntries` with a version that also returns desired priorities:

```go
// buildChildEntries converts child_tickets entries into the "shortID: description"
// format that BuildOrderedItems expects, and collects the desired priority per
// child full ID parsed from each path entry (nil = the p<N> segment was absent,
// meaning clear). File-path entries (e.g.
// "./abcd1234/ticket.slowmo.yaml - p2 - Do something") are resolved to their
// server description; plain-text entries are kept as-is (new child
// descriptions, parsed by ParseNewChildEntry at creation time).
//
//nolint:gocritic // unnamedResult: (entries, priorities) result types are self-evident
func buildChildEntries(ctx context.Context, ft *FileTicket, allChildren []tickets.ChildInfo, state *State) ([]string, map[string]*int64) {
	entries := make([]string, 0, len(ft.ChildTickets))
	priorities := make(map[string]*int64)

	for _, entry := range ft.ChildTickets {
		path := ChildPathFromEntry(entry)
		if !IsChildPath(path) {
			entries = append(entries, entry)

			continue
		}

		childShortID := ShortIDFromChildPath(path)

		childFullID := state.FullID(childShortID)
		if childFullID == "" {
			slog.WarnContext(ctx, "unknown child ticket, skipping", "shortID", childShortID)

			continue
		}

		priorities[childFullID] = ChildEntryPriority(entry)
		entries = append(entries, fmt.Sprintf("%s: %s", childShortID, childDescription(allChildren, childFullID)))
	}

	return entries, priorities
}
```

**(b)** Add the staleness guard (place it right after `buildChildEntries`):

```go
// dropStalePriorities removes priority changes for children whose server
// updated_at has moved since the last pull. The parent-level conflict check
// cannot catch these: a child's priority change does not bump the parent's
// updated_at, so a stale parent file could silently revert a priority set via
// the child's own file, priorities.md, or MCP. Skipped changes are applied on
// the next pull-then-push cycle.
func dropStalePriorities(ctx context.Context, priorities map[string]*int64, childByID map[string]*api.Ticket, state *State) {
	for fullID := range priorities {
		child, ok := childByID[fullID]
		if !ok {
			delete(priorities, fullID)

			continue
		}

		st, ok := state.Tickets[ShortID(fullID)]
		if ok && child.GetUpdatedAt() > st.UpdatedAt {
			slog.WarnContext(ctx, "child updated on server since last pull; skipping priority change", "shortID", ShortID(fullID))
			delete(priorities, fullID)
		}
	}
}
```

**(c)** In `pushChildChanges`, wire both in and set the new child's priority. Replace the body section from the `entries :=` line through the create loop with:

```go
	entries, priorities := buildChildEntries(ctx, ft, allChildren, state)

	// Compute ordering and identify new children.
	items, newDescs := tickets.BuildOrderedItems(entries, existingChildren)
	results := tickets.CalculateOrderValues(items)

	// Apply order and priority changes to existing children.
	childByID := make(map[string]*api.Ticket, len(serverChildren))
	for _, ch := range serverChildren {
		childByID[ch.GetId()] = ch
	}

	dropStalePriorities(ctx, priorities, childByID, state)

	if err := tickets.ApplyOrderUpdates(ctx, c, results, childByID, priorities); err != nil {
		return fmt.Errorf("updating child order: %w", err)
	}

	// Create new child tickets with computed order values.
	for i, r := range results {
		entry, isNew := newDescs[i]
		if !isNew {
			continue
		}

		order := r.NewOrder
		desc, priority := ParseNewChildEntry(entry)

		t := &api.Ticket{
			Description: desc,
			ParentId:    &ticketID,
			Order:       &order,
			Priority:    priority,
		}

		if _, err := c.CreateTicket(ctx, t); err != nil {
			return fmt.Errorf("creating child ticket %q: %w", desc, err)
		}

		slog.InfoContext(ctx, "created child ticket", "description", desc)
	}

	return nil
```

- [ ] **Step 4: Run the sync and tickets tests**

Run: `go test ./slowmo/sync/ ./slowmo/tickets/ -v -run 'TestPushChildChanges|TestApplyOrderUpdates'`
Expected: PASS (all, including the pre-existing `TestPushChildChangesClosedChildNotResurrected`)

- [ ] **Step 5: Run the full suite and lint**

```bash
just test
just lint
```

Expected: all packages pass; lint clean. Fix any `wsl`/`gocritic` complaints by matching the styles above.

- [ ] **Step 6: Format and commit**

```bash
just format
git add slowmo/sync/push.go slowmo/sync/push_test.go
git commit -m "feat(sync): make p<N> child priorities editable on push"
```

---

### Task 5: Documentation

**Files:**
- Modify: `CLAUDE.md` (the `ticket.slowmo.yaml` schema paragraph in the `slowmo/sync/` section)

- [ ] **Step 1: Update the child_tickets format documentation**

In `CLAUDE.md`, find the sentence describing `child_tickets` (inside the paragraph starting `**The \`ticket.slowmo.yaml\` schema**`):

> `child_tickets` is a list of strings of the form `./<childShortID>/ticket.slowmo.yaml - p<priority> - <description>` (the `p<priority>` segment is omitted for children with no priority) — **closed children are omitted**.

Replace it with:

> `child_tickets` is a list of strings of the form `./<childShortID>/ticket.slowmo.yaml - p<priority> - <description>` (the `p<priority>` segment is omitted for children with no priority) — **closed children are omitted**. The `p<priority>` segment is **editable**: on push, changing it updates the child's priority and removing it clears the priority (a deleted line leaves the child untouched; a child changed server-side since the last pull is skipped with a warning). A plain-text entry creates a new child, optionally prefixed `p<N> - ` to set its priority.

- [ ] **Step 2: Verify nothing else references the display-only behavior**

Run: `grep -rn "display-only\|display only" CLAUDE.md docs/superpowers/specs/2026-08-02-child-ticket-priorities-design.md`
Expected: the old spec mentions it (historical, leave it — the new spec supersedes it); CLAUDE.md has no hits.

- [ ] **Step 3: Commit**

```bash
git add CLAUDE.md
git commit -m "docs: document editable p<N> child priority segment"
```

---

### Final verification (after all tasks)

- [ ] `just test` — full suite passes
- [ ] `just lint` — clean
- [ ] `git log --oneline main..HEAD` — shows the five commits above
