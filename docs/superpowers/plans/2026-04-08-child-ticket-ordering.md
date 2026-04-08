# Child Ticket Ordering Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add an `order` column to tickets so child tickets can be reordered via the YAML edit session, using fractional indexing for minimal updates.

**Architecture:** New `DECIMAL` column on `tickets` table, threaded through the protobuf API and Go model. The YAML edit session changes `child_tickets` from "new children only" to "all children (existing + new) in display order," using an 8-char ID prefix to distinguish existing from new. An order calculation function computes minimal fractional order values for moved/inserted items.

**Tech Stack:** Go, PostgreSQL, protobuf/gRPC, gopkg.in/yaml.v3

---

## File Map

| Action | File | Responsibility |
|--------|------|----------------|
| Create | `internal/migrations/13_add_order_to_tickets.up.sql` | Add `order` column |
| Create | `internal/migrations/13_add_order_to_tickets.down.sql` | Drop `order` column |
| Modify | `api/ticket.proto:12-24` | Add `order` field to Ticket message |
| Regen  | `api/ticket.pb.go`, `api/ticket_grpc.pb.go` | Regenerated protobuf code |
| Modify | `internal/tickets/ticket.go:20-33` | Add `Order` field to Ticket struct |
| Modify | `internal/tickets/ticket.go` (all queries) | Add `"order"` to SELECT/INSERT/UPDATE |
| Modify | `internal/tickets/ticket.go:82` | Update `GetTicketsByParent` ORDER BY |
| Modify | `internal/tickets/ticket.go:209-220` | Update `mergeTicket` to include Order |
| Modify | `api/ticket_handler.go:86-134` | Add Order to `aToTicket` conversion |
| Modify | `api/ticket_handler.go:136-169` | Add Order to `ticketToA` conversion |
| Modify | `api/ticket_handler_test.go` | Add Order to conversion tests |
| Modify | `slowmo/tickets/ticket.go:13-23` | Add Order to client-side Ticket struct |
| Modify | `slowmo/tickets/ticket.go:87-113` | Add Order to client-side `aToTicket` |
| Create | `slowmo/tickets/child_order.go` | ID-prefix parsing + order calculation logic |
| Create | `slowmo/tickets/child_order_test.go` | Tests for parsing + order calculation |
| Modify | `slowmo/tickets/edit_ticket.go:39-51` | Change child_tickets field meaning |
| Modify | `slowmo/tickets/edit_ticket.go:64-109` | Pass children to editLoop |
| Modify | `slowmo/tickets/edit_ticket.go:142-220` | Rework editLoop for child reordering |
| Modify | `slowmo/tickets/edit_ticket.go:222-247` | Rework `marshalWithChildren` |
| Modify | `slowmo/tickets/edit_ticket_test.go` | Update tests for new child_tickets format |

---

### Task 1: Database Migration

**Files:**
- Create: `internal/migrations/13_add_order_to_tickets.up.sql`
- Create: `internal/migrations/13_add_order_to_tickets.down.sql`

- [ ] **Step 1: Write the up migration**

```sql
ALTER TABLE tickets ADD COLUMN "order" DECIMAL;
```

- [ ] **Step 2: Write the down migration**

```sql
ALTER TABLE tickets DROP COLUMN "order";
```

- [ ] **Step 3: Commit**

```bash
git add internal/migrations/13_add_order_to_tickets.up.sql internal/migrations/13_add_order_to_tickets.down.sql
git commit -m "add migration 13: order column on tickets"
```

---

### Task 2: Protobuf + Code Generation

**Files:**
- Modify: `api/ticket.proto:12-24`
- Regen: `api/ticket.pb.go`, `api/ticket_grpc.pb.go`

- [ ] **Step 1: Add order field to protobuf Ticket message**

In `api/ticket.proto`, add field 12 to the `Ticket` message:

```protobuf
message Ticket {
  string id = 1;
  string description = 2;
  optional int64 closed_at = 3;
  double days_in_week = 4;
  optional int64 priority = 5;
  optional string parent_id = 6;
  optional int64 start_time = 7;
  optional int64 due_date = 8;
  string notes = 9;
  int64 created_at = 10;
  int64 updated_at = 11;
  optional double order = 12;
}
```

- [ ] **Step 2: Regenerate protobuf Go code**

Run: `just generate`

- [ ] **Step 3: Verify it compiles**

Run: `go build ./...`
Expected: success (the new field is unused so far, but the generated code should compile)

- [ ] **Step 4: Commit**

```bash
git add api/ticket.proto api/ticket.pb.go api/ticket_grpc.pb.go
git commit -m "add order field to Ticket protobuf message"
```

---

### Task 3: Internal Ticket Model + Queries

**Files:**
- Modify: `internal/tickets/ticket.go:20-33` (Ticket struct)
- Modify: `internal/tickets/ticket.go:36-50` (GetTicketsByUserID)
- Modify: `internal/tickets/ticket.go:53-67` (GetTicketByID)
- Modify: `internal/tickets/ticket.go:71-95` (GetTicketsByParent)
- Modify: `internal/tickets/ticket.go:98-124` (GetAncestors)
- Modify: `internal/tickets/ticket.go:127-151` (CreateTicket)
- Modify: `internal/tickets/ticket.go:154-207` (UpdateTicket)
- Modify: `internal/tickets/ticket.go:209-220` (mergeTicket)

- [ ] **Step 1: Add Order field to Ticket struct**

In `internal/tickets/ticket.go`, add the `Order` field to the `Ticket` struct. Place it near the other numeric fields:

```go
type Ticket struct {
	ClosedAt    *time.Time `db:"closed_at" json:"closed_at"`
	StartTime   *time.Time `db:"start_time" json:"start_time"`
	DueDate     *time.Time `db:"due_date" json:"due_date"`
	CreatedAt   time.Time  `db:"created_at" json:"created_at"`
	UpdatedAt   time.Time  `db:"updated_at" json:"updated_at"`
	ParentID    *uuid.UUID `db:"parent_id" json:"parent_id"`
	Description string     `db:"description" json:"description"`
	Notes       string     `db:"notes" json:"notes"`
	ID          uuid.UUID  `db:"id" json:"id"`
	UserID      uuid.UUID  `db:"user_id" json:"user_id"`
	Priority    *int64     `db:"priority" json:"priority"`
	Order       *float64   `db:"order" json:"order"`
	DaysInWeek  float32    `db:"days_in_week" json:"days_in_week"`
}
```

- [ ] **Step 2: Update all SELECT column lists**

Every query that lists ticket columns needs `"order"` added (quoted because it's a SQL reserved word). The column list `id, user_id, description, notes, closed_at, days_in_week, priority, parent_id, start_time, due_date, created_at, updated_at` becomes `id, user_id, description, notes, closed_at, days_in_week, priority, "order", parent_id, start_time, due_date, created_at, updated_at`.

Update these functions:
- `GetTicketsByUserID` (line 38)
- `GetTicketByID` (line 55)
- `GetTicketsByParent` (line 72)
- `GetAncestors` — three occurrences in the recursive CTE (lines 101, 105, 107)

- [ ] **Step 3: Update GetTicketsByParent ORDER BY**

Change line 82 from:

```go
query += " ORDER BY CASE WHEN priority IS NOT NULL THEN 0 ELSE 1 END, priority, id"
```

To:

```go
query += ` ORDER BY CASE WHEN "order" IS NOT NULL THEN 0 ELSE 1 END, "order", CASE WHEN priority IS NOT NULL THEN 0 ELSE 1 END, priority, id`
```

- [ ] **Step 4: Update CreateTicket**

Add `"order"` to the INSERT column list and VALUES list, and add `"order": ticket.Order` to the `pgx.NamedArgs` map. The INSERT becomes:

```go
"INSERT INTO tickets (id, user_id, description, notes, closed_at, days_in_week, priority, \"order\", parent_id, start_time, due_date) VALUES (@id, @user_id, @description, @notes, @closed_at, @days_in_week, @priority, @order, @parent_id, @start_time, @due_date) RETURNING created_at, updated_at"
```

And add to the named args:

```go
"order": ticket.Order,
```

- [ ] **Step 5: Update UpdateTicket**

Add `"order"` to the UPDATE SET clause and the SELECT within `UpdateTicket`. The UPDATE becomes:

```go
`UPDATE tickets SET description = @description, notes = @notes, closed_at = @closed_at, days_in_week = @days_in_week, priority = @priority, "order" = @order, parent_id = @parent_id, start_time = @start_time, due_date = @due_date WHERE user_id = @user_id AND id = @id RETURNING updated_at`
```

And add `"order": newTicket.Order` to the named args.

- [ ] **Step 6: Update mergeTicket**

Add Order to the `mergeTicket` function:

```go
func mergeTicket(old, updated *Ticket) *Ticket {
	old.Description = updated.Description
	old.Notes = updated.Notes
	old.Priority = updated.Priority
	old.Order = updated.Order
	old.DaysInWeek = updated.DaysInWeek
	old.ParentID = updated.ParentID
	old.ClosedAt = updated.ClosedAt
	old.StartTime = updated.StartTime
	old.DueDate = updated.DueDate

	return old
}
```

- [ ] **Step 7: Verify it compiles**

Run: `go build ./...`
Expected: success

- [ ] **Step 8: Commit**

```bash
git add internal/tickets/ticket.go
git commit -m "add Order field to Ticket model and all queries"
```

---

### Task 4: API Handler Conversions + Tests

**Files:**
- Modify: `api/ticket_handler.go:86-134` (`aToTicket`)
- Modify: `api/ticket_handler.go:136-169` (`ticketToA`)
- Modify: `api/ticket_handler_test.go`

- [ ] **Step 1: Write failing test for aToTicket with Order**

In `api/ticket_handler_test.go`, add a new test case to the `TestAToTicket` table:

```go
{
	name: "ticket with order",
	input: &Ticket{
		Id:          "00000000-0000-0000-0000-000000000006",
		Description: "Ordered ticket",
		Order:       float64Ptr(3.5),
	},
	expected: &tickets.Ticket{
		ID:          uuid.MustParse("00000000-0000-0000-0000-000000000006"),
		Description: "Ordered ticket",
		Order:       float64Ptr(3.5),
	},
},
```

Add the `float64Ptr` helper next to the existing `int64Ptr`:

```go
func float64Ptr(f float64) *float64 {
	return &f
}
```

Add Order to `assertTicketFieldsMatch`:

```go
switch {
case result.Order == nil && expected.Order == nil:
	// both nil, ok
case result.Order == nil || expected.Order == nil:
	t.Errorf("Order mismatch: got %v, want %v", result.Order, expected.Order)
case *result.Order != *expected.Order:
	t.Errorf("Order mismatch: got %f, want %f", *result.Order, *expected.Order)
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `go test -run TestAToTicket ./api/`
Expected: FAIL — `aToTicket` doesn't set Order yet

- [ ] **Step 3: Implement aToTicket Order conversion**

In `api/ticket_handler.go`, in the `aToTicket` function, add after setting `ParentID` (around line 116):

```go
t := &tickets.Ticket{
	ID:          id,
	Description: a.GetDescription(),
	Notes:       a.GetNotes(),
	DaysInWeek:  float32(a.GetDaysInWeek()),
	Priority:    a.Priority,
	Order:       a.Order,
	ParentID:    parentID,
}
```

- [ ] **Step 4: Run test to verify it passes**

Run: `go test -run TestAToTicket ./api/`
Expected: PASS

- [ ] **Step 5: Write failing test for ticketToA with Order**

In `api/ticket_handler_test.go`, add a test case to the `TestTicketToA` table:

```go
{
	name: "ticket with order",
	input: &tickets.Ticket{
		ID:          uuid.MustParse("00000000-0000-0000-0000-000000000006"),
		Description: "Ordered ticket",
		Order:       float64Ptr(3.5),
	},
	expected: &Ticket{
		Id:          "00000000-0000-0000-0000-000000000006",
		Description: "Ordered ticket",
		Order:       float64Ptr(3.5),
	},
},
```

Add Order to `assertTicketToAFieldsMatch`:

```go
switch {
case result.Order == nil && expected.Order == nil:
	// both nil, ok
case result.Order == nil || expected.Order == nil:
	t.Errorf("Order mismatch: got %v, want %v", result.Order, expected.Order)
case *result.Order != *expected.Order:
	t.Errorf("Order mismatch: got %f, want %f", *result.Order, *expected.Order)
}
```

- [ ] **Step 6: Run test to verify it fails**

Run: `go test -run TestTicketToA ./api/`
Expected: FAIL — `ticketToA` doesn't set Order yet

- [ ] **Step 7: Implement ticketToA Order conversion**

In `api/ticket_handler.go`, in the `ticketToA` function, add Order to the struct literal:

```go
a := &Ticket{
	Id:          t.ID.String(),
	Description: t.Description,
	Notes:       t.Notes,
	DaysInWeek:  float64(t.DaysInWeek),
	Priority:    t.Priority,
	Order:       t.Order,
	CreatedAt:   t.CreatedAt.UnixNano(),
	UpdatedAt:   t.UpdatedAt.UnixNano(),
}
```

- [ ] **Step 8: Run test to verify it passes**

Run: `go test -run TestTicketToA ./api/`
Expected: PASS

- [ ] **Step 9: Run all tests**

Run: `just test`
Expected: all tests pass

- [ ] **Step 10: Commit**

```bash
git add api/ticket_handler.go api/ticket_handler_test.go
git commit -m "add Order to API handler ticket conversions"
```

---

### Task 5: Client-Side Ticket Struct

**Files:**
- Modify: `slowmo/tickets/ticket.go:13-23` (Ticket struct)
- Modify: `slowmo/tickets/ticket.go:87-113` (`aToTicket` conversion)

- [ ] **Step 1: Add Order to client Ticket struct**

In `slowmo/tickets/ticket.go`, add Order to the Ticket struct:

```go
type Ticket struct {
	ClosedAt    *time.Time `json:"closed_at"`
	StartTime   *time.Time `json:"start_time"`
	DueDate     *time.Time `json:"due_date"`
	ParentID    *string    `json:"parent_id"`
	Description string     `json:"description"`
	Notes       string     `json:"notes"`
	ID          string     `json:"id"`
	Priority    *int64     `json:"priority"`
	Order       *float64   `json:"order"`
	DaysInWeek  float32    `json:"days_in_week"`
}
```

- [ ] **Step 2: Add Order to client aToTicket**

In the `aToTicket` function, add Order:

```go
func aToTicket(a *api.Ticket) Ticket {
	t := Ticket{
		ID:          a.GetId(),
		Description: a.GetDescription(),
		Notes:       a.GetNotes(),
		DaysInWeek:  float32(a.GetDaysInWeek()),
		Priority:    a.Priority,
		Order:       a.Order,
		ParentID:    a.ParentId,
	}
```

- [ ] **Step 3: Verify it compiles and tests pass**

Run: `go test ./slowmo/tickets/...`
Expected: PASS

- [ ] **Step 4: Commit**

```bash
git add slowmo/tickets/ticket.go
git commit -m "add Order to client-side Ticket struct"
```

---

### Task 6: Child Order Parsing and Calculation Logic

This is the core logic in a new file. It handles:
1. Parsing ID-prefixed strings to identify existing children
2. Calculating minimal fractional order values

**Files:**
- Create: `slowmo/tickets/child_order.go`
- Create: `slowmo/tickets/child_order_test.go`

- [ ] **Step 1: Write failing test for parseChildEntries**

Create `slowmo/tickets/child_order_test.go`:

```go
package tickets

import (
	"testing"
)

func TestParseChildEntries(t *testing.T) {
	t.Parallel()

	children := []childInfo{
		{id: "019632ab-1234-7000-8000-000000000001", description: "Fix login bug"},
		{id: "019632ab-1234-7000-8000-000000000002", description: "Add caching"},
	}

	entries := []string{
		"019632ab: Fix login bug",
		"019632ab: Add caching",
		"Write documentation",
	}

	// This should fail: function doesn't exist yet
	existing, newDescs, err := parseChildEntries(entries, children)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(existing) != 2 {
		t.Fatalf("expected 2 existing, got %d", len(existing))
	}

	if existing[0].id != children[0].id {
		t.Errorf("expected first existing id %s, got %s", children[0].id, existing[0].id)
	}

	if existing[1].id != children[1].id {
		t.Errorf("expected second existing id %s, got %s", children[1].id, existing[1].id)
	}

	if len(newDescs) != 1 {
		t.Fatalf("expected 1 new, got %d", len(newDescs))
	}

	if newDescs[0] != "Write documentation" {
		t.Errorf("expected new desc 'Write documentation', got %q", newDescs[0])
	}
}

func TestParseChildEntriesMissingExistingChild(t *testing.T) {
	t.Parallel()

	children := []childInfo{
		{id: "019632ab-1234-7000-8000-000000000001", description: "Fix login bug"},
		{id: "019632ab-1234-7000-8000-000000000002", description: "Add caching"},
	}

	// Only one of two existing children present — should error
	entries := []string{
		"019632ab: Fix login bug",
		"Write documentation",
	}

	_, _, err := parseChildEntries(entries, children)
	if err == nil {
		t.Fatal("expected error for missing existing child")
	}
}

func TestParseChildEntriesAmbiguousPrefix(t *testing.T) {
	t.Parallel()

	// Two children share the same 8-char prefix
	children := []childInfo{
		{id: "019632ab-1234-7000-8000-000000000001", description: "Fix login bug"},
		{id: "019632ab-5678-7000-8000-000000000002", description: "Add caching"},
	}

	entries := []string{
		"019632ab: Fix login bug",
		"019632ab: Add caching",
	}

	existing, _, err := parseChildEntries(entries, children)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Should disambiguate by description
	if existing[0].id != children[0].id {
		t.Errorf("expected first to match %s, got %s", children[0].id, existing[0].id)
	}

	if existing[1].id != children[1].id {
		t.Errorf("expected second to match %s, got %s", children[1].id, existing[1].id)
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `go test -run TestParseChildEntries ./slowmo/tickets/`
Expected: FAIL — compilation error, function doesn't exist

- [ ] **Step 3: Implement parseChildEntries**

Create `slowmo/tickets/child_order.go`:

```go
package tickets

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

var (
	errMissingChild = errors.New("existing child ticket missing from list")
	// Matches "abcd1234: description" — 8 hex chars, colon, space, then description.
	childPrefixRe = regexp.MustCompile(`^([0-9a-f]{8}): (.+)$`)
)

// childInfo holds the ID, description, and order of a child ticket.
type childInfo struct {
	id          string
	description string
	order       *float64
}

// parseChildEntries separates a list of child_tickets strings into existing
// children (matched by 8-char ID prefix) and new children (bare descriptions).
// Returns an error if any existing child from the original list is missing.
func parseChildEntries(entries []string, existingChildren []childInfo) ([]childInfo, []string, error) {
	// Track which existing children have been matched.
	matched := make(map[string]bool, len(existingChildren))

	var existing []childInfo
	var newDescs []string

	for _, entry := range entries {
		m := childPrefixRe.FindStringSubmatch(entry)
		if m == nil {
			// No ID prefix — this is a new child.
			newDescs = append(newDescs, entry)
			continue
		}

		prefix := m[1]
		desc := m[2]

		child, err := matchChild(prefix, desc, existingChildren, matched)
		if err != nil {
			return nil, nil, err
		}

		matched[child.id] = true
		existing = append(existing, child)
	}

	// Verify all existing children are present.
	for _, c := range existingChildren {
		if !matched[c.id] {
			return nil, nil, fmt.Errorf("%w: %s (%s)", errMissingChild, c.id, c.description)
		}
	}

	return existing, newDescs, nil
}

// matchChild finds the existing child matching a prefix and optional description.
// If the prefix is ambiguous, uses the description to disambiguate.
func matchChild(prefix, desc string, children []childInfo, alreadyMatched map[string]bool) (childInfo, error) {
	var candidates []childInfo

	for _, c := range children {
		if strings.HasPrefix(c.id, prefix) && !alreadyMatched[c.id] {
			candidates = append(candidates, c)
		}
	}

	if len(candidates) == 0 {
		return childInfo{}, fmt.Errorf("no existing child matches prefix %q", prefix)
	}

	if len(candidates) == 1 {
		return candidates[0], nil
	}

	// Ambiguous prefix — match by description.
	for _, c := range candidates {
		if c.description == desc {
			return c, nil
		}
	}

	return childInfo{}, fmt.Errorf("ambiguous prefix %q with description %q: no exact match", prefix, desc)
}
```

- [ ] **Step 4: Run tests to verify they pass**

Run: `go test -run TestParseChildEntries ./slowmo/tickets/`
Expected: PASS

- [ ] **Step 5: Write failing tests for calculateOrderValues**

Add to `slowmo/tickets/child_order_test.go`:

```go
func float64Ptr(f float64) *float64 {
	return &f
}

func TestCalculateOrderValuesFirstTime(t *testing.T) {
	t.Parallel()

	// No prior order values — assign 1.0, 2.0, 3.0
	items := []orderItem{
		{id: "a", existingOrder: nil},
		{id: "b", existingOrder: nil},
		{id: "c", existingOrder: nil},
	}

	result := calculateOrderValues(items)

	expected := []float64{1.0, 2.0, 3.0}
	for i, r := range result {
		if r.newOrder != expected[i] {
			t.Errorf("item %d: expected order %f, got %f", i, expected[i], r.newOrder)
		}
	}
}

func TestCalculateOrderValuesNoChange(t *testing.T) {
	t.Parallel()

	// Already in correct order — no changes needed
	items := []orderItem{
		{id: "a", existingOrder: float64Ptr(1.0)},
		{id: "b", existingOrder: float64Ptr(2.0)},
		{id: "c", existingOrder: float64Ptr(3.0)},
	}

	result := calculateOrderValues(items)

	for _, r := range result {
		if r.changed {
			t.Errorf("item %s should not have changed, got new order %f", r.id, r.newOrder)
		}
	}
}

func TestCalculateOrderValuesInsertBetween(t *testing.T) {
	t.Parallel()

	// Move item c between a and b
	items := []orderItem{
		{id: "a", existingOrder: float64Ptr(1.0)},
		{id: "c", existingOrder: float64Ptr(3.0)},
		{id: "b", existingOrder: float64Ptr(2.0)},
	}

	result := calculateOrderValues(items)

	// a stays at 1.0 (unchanged)
	if result[0].changed {
		t.Errorf("item a should not have changed")
	}

	// c moved between 1.0 and 2.0 → 1.5
	if !result[1].changed || result[1].newOrder != 1.5 {
		t.Errorf("item c: expected changed=true, order=1.5, got changed=%v, order=%f", result[1].changed, result[1].newOrder)
	}

	// b stays at 2.0 (unchanged)
	if result[2].changed {
		t.Errorf("item b should not have changed")
	}
}

func TestCalculateOrderValuesInsertAtStart(t *testing.T) {
	t.Parallel()

	// Move item c before a
	items := []orderItem{
		{id: "c", existingOrder: float64Ptr(3.0)},
		{id: "a", existingOrder: float64Ptr(1.0)},
		{id: "b", existingOrder: float64Ptr(2.0)},
	}

	result := calculateOrderValues(items)

	// c should be before a(1.0) → 0.0
	if !result[0].changed || result[0].newOrder != 0.0 {
		t.Errorf("item c: expected changed=true, order=0.0, got changed=%v, order=%f", result[0].changed, result[0].newOrder)
	}

	// a stays at 1.0
	if result[1].changed {
		t.Errorf("item a should not have changed")
	}

	// b stays at 2.0
	if result[2].changed {
		t.Errorf("item b should not have changed")
	}
}

func TestCalculateOrderValuesInsertAtEnd(t *testing.T) {
	t.Parallel()

	// Move item a after c
	items := []orderItem{
		{id: "b", existingOrder: float64Ptr(2.0)},
		{id: "c", existingOrder: float64Ptr(3.0)},
		{id: "a", existingOrder: float64Ptr(1.0)},
	}

	result := calculateOrderValues(items)

	// b stays at 2.0
	if result[0].changed {
		t.Errorf("item b should not have changed")
	}

	// c stays at 3.0
	if result[1].changed {
		t.Errorf("item c should not have changed")
	}

	// a should be after c(3.0) → 4.0
	if !result[2].changed || result[2].newOrder != 4.0 {
		t.Errorf("item a: expected changed=true, order=4.0, got changed=%v, order=%f", result[2].changed, result[2].newOrder)
	}
}

func TestCalculateOrderValuesNewItemBetween(t *testing.T) {
	t.Parallel()

	// New item (no existing order) inserted between two existing items
	items := []orderItem{
		{id: "a", existingOrder: float64Ptr(1.0)},
		{id: "new", existingOrder: nil},
		{id: "b", existingOrder: float64Ptr(2.0)},
	}

	result := calculateOrderValues(items)

	// a stays at 1.0
	if result[0].changed {
		t.Errorf("item a should not have changed")
	}

	// new item between 1.0 and 2.0 → 1.5
	if !result[1].changed || result[1].newOrder != 1.5 {
		t.Errorf("new item: expected changed=true, order=1.5, got changed=%v, order=%f", result[1].changed, result[1].newOrder)
	}

	// b stays at 2.0
	if result[2].changed {
		t.Errorf("item b should not have changed")
	}
}
```

- [ ] **Step 6: Run tests to verify they fail**

Run: `go test -run TestCalculateOrder ./slowmo/tickets/`
Expected: FAIL — `orderItem` and `calculateOrderValues` don't exist

- [ ] **Step 7: Implement calculateOrderValues**

Add to `slowmo/tickets/child_order.go`:

```go
// orderItem represents a single item in the ordered list.
type orderItem struct {
	id            string
	existingOrder *float64
	newOrder      float64
	changed       bool
}

// calculateOrderValues assigns fractional order values to a list of items,
// minimizing changes. Items that haven't moved keep their existing order.
// New items and moved items get values computed from their neighbors.
func calculateOrderValues(items []orderItem) []orderItem {
	if len(items) == 0 {
		return items
	}

	// Check if all items lack order values (first-time ordering).
	allNil := true
	for _, item := range items {
		if item.existingOrder != nil {
			allNil = false
			break
		}
	}

	if allNil {
		for i := range items {
			items[i].newOrder = float64(i + 1)
			items[i].changed = true
		}
		return items
	}

	// First pass: identify which items are "in place" — their existing order
	// values form a non-decreasing subsequence matching their position order.
	// Items not in this subsequence need new order values.
	inPlace := findInPlaceItems(items)

	// Second pass: assign order values.
	// Items marked in-place keep their existing order.
	// Others get values computed from their neighbors.
	for i := range items {
		if inPlace[i] {
			items[i].newOrder = *items[i].existingOrder
			items[i].changed = false
		} else {
			items[i].newOrder = orderBetween(items, i, inPlace)
			items[i].changed = true
		}
	}

	return items
}

// findInPlaceItems identifies items whose existing order values are already
// in the correct relative sequence. Uses longest non-decreasing subsequence
// of existing order values that respects position order.
func findInPlaceItems(items []orderItem) []bool {
	inPlace := make([]bool, len(items))

	// Find the longest non-decreasing subsequence of existing order values.
	// Items without existing order are always "moved."
	type seqEntry struct {
		index int
		order float64
	}

	var seq []seqEntry
	for i, item := range items {
		if item.existingOrder != nil {
			seq = append(seq, seqEntry{index: i, order: *item.existingOrder})
		}
	}

	if len(seq) == 0 {
		return inPlace
	}

	// Find longest non-decreasing subsequence indices.
	lnds := longestNonDecreasingSubseq(seq)

	for _, idx := range lnds {
		inPlace[idx] = true
	}

	return inPlace
}

// longestNonDecreasingSubseq finds the longest non-decreasing subsequence
// by order value and returns the original item indices.
func longestNonDecreasingSubseq(seq []seqEntry) []int {
	n := len(seq)
	if n == 0 {
		return nil
	}

	// dp[i] = length of longest non-decreasing subseq ending at i
	dp := make([]int, n)
	prev := make([]int, n)
	for i := range dp {
		dp[i] = 1
		prev[i] = -1
	}

	bestLen := 1
	bestEnd := 0

	for i := 1; i < n; i++ {
		for j := 0; j < i; j++ {
			if seq[j].order <= seq[i].order && dp[j]+1 > dp[i] {
				dp[i] = dp[j] + 1
				prev[i] = j
			}
		}
		if dp[i] > bestLen {
			bestLen = dp[i]
			bestEnd = i
		}
	}

	// Reconstruct the subsequence.
	result := make([]int, bestLen)
	idx := bestEnd
	for i := bestLen - 1; i >= 0; i-- {
		result[i] = seq[idx].index
		idx = prev[idx]
	}

	return result
}

type seqEntry struct {
	index int
	order float64
}

// orderBetween computes an order value for items[i] based on its nearest
// in-place neighbors.
func orderBetween(items []orderItem, i int, inPlace []bool) float64 {
	var prevOrder, nextOrder *float64

	// Find nearest in-place predecessor.
	for j := i - 1; j >= 0; j-- {
		if inPlace[j] || items[j].changed {
			o := items[j].newOrder
			prevOrder = &o
			break
		}
	}

	// Find nearest in-place successor.
	for j := i + 1; j < len(items); j++ {
		if inPlace[j] {
			o := *items[j].existingOrder
			nextOrder = &o
			break
		}
	}

	switch {
	case prevOrder != nil && nextOrder != nil:
		return (*prevOrder + *nextOrder) / 2
	case prevOrder != nil:
		return *prevOrder + 1.0
	case nextOrder != nil:
		return *nextOrder - 1.0
	default:
		return float64(i + 1)
	}
}
```

Note: `seqEntry` is defined once at package level. The `findInPlaceItems` function uses it as a local variable type — do not redefine it inside the function.

- [ ] **Step 8: Run tests to verify they pass**

Run: `go test -run "TestParseChildEntries|TestCalculateOrder" ./slowmo/tickets/`
Expected: PASS

- [ ] **Step 9: Commit**

```bash
git add slowmo/tickets/child_order.go slowmo/tickets/child_order_test.go
git commit -m "add child order parsing and fractional order calculation"
```

---

### Task 7: Rework Editor Marshaling

Change `marshalWithChildren` to include existing children as ID-prefixed entries in the `child_tickets` list instead of comments.

**Files:**
- Modify: `slowmo/tickets/edit_ticket.go:39-51` (editableTicket struct)
- Modify: `slowmo/tickets/edit_ticket.go:222-247` (marshalWithChildren)

- [ ] **Step 1: Write failing test for new marshal format**

In `slowmo/tickets/child_order_test.go`, add:

```go
func TestFormatChildEntries(t *testing.T) {
	t.Parallel()

	children := []childInfo{
		{id: "019632ab-1234-7000-8000-000000000001", description: "Fix login bug", order: float64Ptr(1.0)},
		{id: "019632ab-5678-7000-8000-000000000002", description: "Add caching", order: float64Ptr(2.0)},
	}

	entries := formatChildEntries(children)

	if len(entries) != 2 {
		t.Fatalf("expected 2 entries, got %d", len(entries))
	}

	if entries[0] != "019632ab: Fix login bug" {
		t.Errorf("expected '019632ab: Fix login bug', got %q", entries[0])
	}

	if entries[1] != "019632ab: Add caching" {
		t.Errorf("expected '019632ab: Add caching', got %q", entries[1])
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `go test -run TestFormatChildEntries ./slowmo/tickets/`
Expected: FAIL — `formatChildEntries` doesn't exist

- [ ] **Step 3: Implement formatChildEntries**

Add to `slowmo/tickets/child_order.go`:

```go
// formatChildEntries converts child ticket info into ID-prefixed strings
// for the YAML editor. Each entry is "abcd1234: Description".
func formatChildEntries(children []childInfo) []string {
	entries := make([]string, len(children))

	for i, c := range children {
		prefix := c.id[:8]
		entries[i] = fmt.Sprintf("%s: %s", prefix, c.description)
	}

	return entries
}
```

- [ ] **Step 4: Run test to verify it passes**

Run: `go test -run TestFormatChildEntries ./slowmo/tickets/`
Expected: PASS

- [ ] **Step 5: Update marshalWithChildren**

In `slowmo/tickets/edit_ticket.go`, change `marshalWithChildren` to populate `child_tickets` with existing children instead of appending comments. The function signature changes to accept `[]childInfo` instead of `[]*api.Ticket`:

```go
func marshalWithChildren(et editableTicket, children []childInfo) ([]byte, error) {
	et.ChildTickets = formatChildEntries(children)

	return yaml.Marshal(et)
}
```

- [ ] **Step 6: Verify it compiles**

Run: `go build ./slowmo/tickets/...`
Expected: may fail — callers need to be updated (Task 8)

- [ ] **Step 7: Commit**

```bash
git add slowmo/tickets/edit_ticket.go slowmo/tickets/child_order.go slowmo/tickets/child_order_test.go
git commit -m "rework marshalWithChildren to use ID-prefixed child entries"
```

---

### Task 8: Rework EditTicket and editLoop

This is the integration task. Wire up the new child ordering logic into the edit workflow.

**Files:**
- Modify: `slowmo/tickets/edit_ticket.go:64-109` (EditTicket)
- Modify: `slowmo/tickets/edit_ticket.go:142-220` (editLoop)
- Modify: `slowmo/tickets/edit_ticket.go:270-283` (parseEditableTicket — validation change)
- Modify: `slowmo/tickets/edit_ticket.go:298-330` (validateEditable — remove child desc validation)
- Modify: `slowmo/tickets/edit_ticket.go:404-419` (createChildTickets — add order param)

- [ ] **Step 1: Update EditTicket to build childInfo list**

In `EditTicket`, after calling `findChildren`, convert the `[]*api.Ticket` children into `[]childInfo` sorted by order, then priority, then id. Replace the call to `marshalWithChildren`:

```go
func EditTicket(c EditClient, u ui.Interactor, ticketID string) error {
	allTickets, err := c.GetTickets()
	if err != nil {
		return fmt.Errorf("fetching tickets: %w", err)
	}

	ticket, err := findTicketInList(allTickets, ticketID)
	if err != nil {
		return err
	}

	apiChildren := findChildren(allTickets, ticketID)
	children := apiChildrenToInfo(apiChildren)

	internal := aToTicket(ticket)
	et := ticketToEditable(&internal, u.Location())

	apiTimes, err := c.GetTimes(&api.TimeQuery{TicketIds: []string{ticketID}})
	if err != nil {
		return fmt.Errorf("fetching times: %w", err)
	}

	times := make([]Time, 0, len(apiTimes))
	for _, t := range apiTimes {
		times = append(times, aToTime(t))
	}

	apiAmounts, err := c.GetAmounts(&api.AmountQuery{TicketIds: []string{ticketID}})
	if err != nil {
		return fmt.Errorf("fetching amounts: %w", err)
	}

	amounts := make([]Amount, 0, len(apiAmounts))
	for _, a := range apiAmounts {
		amounts = append(amounts, aToAmount(a))
	}

	et.Times = timesToEditable(times, u.Location())
	et.Amounts = amountsToEditable(amounts, u.Location())

	content, err := marshalWithChildren(et, children)
	if err != nil {
		return fmt.Errorf("marshaling ticket to YAML: %w", err)
	}

	return editLoop(c, u, content, ticket.GetId(), children, times, amounts)
}
```

- [ ] **Step 2: Add apiChildrenToInfo helper**

Add to `slowmo/tickets/child_order.go`:

```go
import "sort"

// apiChildrenToInfo converts API ticket children into childInfo structs,
// sorted by order (nulls last), then priority (nulls last), then id.
func apiChildrenToInfo(tickets []*api.Ticket) []childInfo {
	children := make([]childInfo, len(tickets))

	for i, t := range tickets {
		children[i] = childInfo{
			id:          t.GetId(),
			description: t.GetDescription(),
			order:       t.Order,
		}
	}

	sort.Slice(children, func(i, j int) bool {
		oi, oj := children[i].order, children[j].order

		switch {
		case oi != nil && oj != nil:
			return *oi < *oj
		case oi != nil:
			return true
		case oj != nil:
			return false
		default:
			return children[i].id < children[j].id
		}
	})

	return children
}
```

Add the import for `"sort"` and `"git.sr.ht/~mr_mattr/slowmonster/api"` to the top of `child_order.go`.

- [ ] **Step 3: Update editLoop with unified child ordering**

Change `editLoop` to accept `children []childInfo`. The key change: after parsing the YAML, validate existing children are present, then build a unified order list (interleaving existing and new children in their YAML position), compute minimal order changes, and apply them.

```go
func editLoop(c EditClient, u ui.Interactor, content []byte, ticketID string, children []childInfo, origTimes []Time, origAmounts []Amount) error {
	for {
		edited, editErr := u.Edit(content, ".yaml")
		if editErr != nil {
			return fmt.Errorf("editing ticket: %w", editErr)
		}

		if strings.TrimSpace(string(edited)) == "" {
			u.Displayln("Empty file, aborting edit.")
			return nil
		}

		parsed, parseErr := parseEditableTicket(edited, u.Location())
		if parseErr != nil {
			u.Displayf("Error: %s\n", parseErr)
			content = prependError(edited, parseErr)
			continue
		}

		// Validate all existing children are still present.
		_, _, parseErr = parseChildEntries(parsed.ChildTickets, children)
		if parseErr != nil {
			u.Displayf("Error: %s\n", parseErr)
			content = prependError(edited, parseErr)
			continue
		}

		newTimes, parseErr := convertEditableTimes(parsed.Times, ticketID, u.Location())
		if parseErr != nil {
			u.Displayf("Error: %s\n", parseErr)
			content = prependError(edited, parseErr)
			continue
		}

		newAmounts, parseErr := convertEditableAmounts(parsed.Amounts, ticketID, u.Location())
		if parseErr != nil {
			u.Displayf("Error: %s\n", parseErr)
			content = prependError(edited, parseErr)
			continue
		}

		// Build unified order list and compute minimal order changes.
		allItems, newDescs := buildOrderedItems(parsed.ChildTickets, children)
		results := calculateOrderValues(allItems)

		updated := editableToAPI(&parsed, ticketID)

		if err := c.UpdateTicket(updated); err != nil {
			return fmt.Errorf("updating ticket: %w", err)
		}

		u.Displayf("Ticket %s updated.\n", ticketID)

		if err := applyOrderUpdates(c, results); err != nil {
			return fmt.Errorf("updating child order: %w", err)
		}

		if err := createOrderedChildTickets(c, u, ticketID, results, newDescs); err != nil {
			return err
		}

		td := diffTimes(origTimes, newTimes)
		ad := diffAmounts(origAmounts, newAmounts)

		displayTimeDiff(u, td)
		displayAmountDiff(u, ad)

		hasTimeChanges := len(td.Creates)+len(td.Updates)+len(td.Deletes) > 0
		hasAmountChanges := len(ad.Creates)+len(ad.Updates)+len(ad.Deletes) > 0

		if hasTimeChanges || hasAmountChanges {
			if waitErr := u.Wait(); waitErr != nil {
				return fmt.Errorf("error getting user input on diff: %w", waitErr)
			}
		}

		if hasTimeChanges {
			if err := submitTimeUpdates(c, td); err != nil {
				return fmt.Errorf("submitting time updates: %w", err)
			}
		}

		if hasAmountChanges {
			if err := submitAmountUpdates(c, ad); err != nil {
				return fmt.Errorf("submitting amount updates: %w", err)
			}
		}

		return nil
	}
}
```

- [ ] **Step 4: Add buildOrderedItems**

Add to `slowmo/tickets/child_order.go`:

```go
// buildOrderedItems creates a unified orderItem list from YAML entries,
// interleaving existing and new children in their YAML position order.
// Returns the items and a map from item index to new ticket description.
func buildOrderedItems(entries []string, existingChildren []childInfo) ([]orderItem, map[int]string) {
	matched := make(map[string]bool)
	items := make([]orderItem, 0, len(entries))
	newDescs := make(map[int]string)

	for _, entry := range entries {
		m := childPrefixRe.FindStringSubmatch(entry)
		if m == nil {
			// New child — no existing order.
			idx := len(items)
			items = append(items, orderItem{id: "", existingOrder: nil})
			newDescs[idx] = entry
			continue
		}

		prefix := m[1]
		desc := m[2]

		child, err := matchChild(prefix, desc, existingChildren, matched)
		if err != nil {
			// Should not happen — parseChildEntries already validated.
			continue
		}

		matched[child.id] = true
		items = append(items, orderItem{id: child.id, existingOrder: child.order})
	}

	return items, newDescs
}
```

- [ ] **Step 5: Add applyOrderUpdates**

Add to `slowmo/tickets/child_order.go`:

```go
// applyOrderUpdates sends order updates for existing children that changed position.
func applyOrderUpdates(c client.TicketClient, results []orderItem) error {
	for _, r := range results {
		if r.id == "" || !r.changed {
			continue
		}

		order := r.newOrder

		if err := c.UpdateTicket(&api.Ticket{
			Id:    r.id,
			Order: &order,
		}); err != nil {
			return fmt.Errorf("updating order for ticket %s: %w", r.id, err)
		}
	}

	return nil
}
```

Add `"git.sr.ht/~mr_mattr/slowmonster/slowmo/client"` to the imports in `child_order.go`.

- [ ] **Step 6: Add createOrderedChildTickets**

Add to `slowmo/tickets/child_order.go`:

```go
// createOrderedChildTickets creates new child tickets with their computed order values.
func createOrderedChildTickets(c client.TicketClient, u ui.Interactor, parentID string, results []orderItem, newDescs map[int]string) error {
	for i, r := range results {
		desc, isNew := newDescs[i]
		if !isNew {
			continue
		}

		order := r.newOrder

		t := &api.Ticket{
			Description: desc,
			ParentId:    &parentID,
			Order:       &order,
		}

		if err := c.CreateTicket(t); err != nil {
			return fmt.Errorf("creating child ticket %q: %w", desc, err)
		}

		u.Displayf("  Created child ticket: %s\n", desc)
	}

	return nil
}
```

- [ ] **Step 7: Remove old createChildTickets function**

Delete the old `createChildTickets` function from `edit_ticket.go` (lines 404-419) — it's replaced by `createOrderedChildTickets`.

- [ ] **Step 9: Verify it compiles**

Run: `go build ./...`
Expected: success

- [ ] **Step 10: Commit**

```bash
git add slowmo/tickets/edit_ticket.go slowmo/tickets/child_order.go
git commit -m "wire child ordering into edit loop"
```

---

### Task 9: Update Edit Ticket Tests

**Files:**
- Modify: `slowmo/tickets/edit_ticket_test.go`

- [ ] **Step 1: Update TestEditTicketShowsExistingChildren**

This test currently verifies that existing children appear as comments. Update it to verify they appear as ID-prefixed entries in `child_tickets`:

```go
func TestEditTicketShowsExistingChildren(t *testing.T) {
	t.Parallel()

	closedAt := int64(1743400000000000000)
	parentID := "1"

	parent := &api.Ticket{
		Id:          "1",
		Description: "Parent ticket",
	}
	child1 := &api.Ticket{
		Id:          "019632ab-1234-7000-8000-000000000001",
		Description: "Open child",
		ParentId:    &parentID,
	}
	child2 := &api.Ticket{
		Id:          "019632ab-5678-7000-8000-000000000002",
		Description: "Closed child",
		ParentId:    &parentID,
		ClosedAt:    &closedAt,
	}

	c := newTestEditClient(parent, child1, child2)
	u := testhelper.NewReturner()

	// The editor should show child tickets as ID-prefixed entries.
	// Return them unchanged to verify round-trip.
	editedYAML := []byte("description: Parent ticket\nnotes: \"\"\nparent_id: null\npriority: null\ndays_in_week: 0\nstart_time: \"\"\ndue_date: \"\"\nclosed_at: \"\"\nchild_tickets:\n- \"019632ab: Open child\"\n- \"019632ab: Closed child\"\ntimes: []\namounts: []\n")
	u.SetEditQueue(editedYAML)

	if err := tickets.EditTicket(c, u, "1"); err != nil {
		t.Fatalf("EditTicket failed: %v", err)
	}
}
```

- [ ] **Step 2: Update TestEditTicketCreatesChildTickets**

Update to include existing children in the list alongside new ones:

```go
func TestEditTicketCreatesChildTickets(t *testing.T) {
	t.Parallel()

	original := &api.Ticket{
		Id:          "1",
		Description: "Parent ticket",
	}

	c := newTestEditClient(original)
	u := testhelper.NewReturner()

	// No existing children, just new ones
	editedYAML := []byte("description: Parent ticket\nnotes: \"\"\nparent_id: null\npriority: null\ndays_in_week: 0\nstart_time: \"\"\ndue_date: \"\"\nclosed_at: \"\"\nchild_tickets:\n- \"Task A\"\n- \"Task B\"\ntimes: []\namounts: []\n")
	u.SetEditQueue(editedYAML)

	if err := tickets.EditTicket(c, u, "1"); err != nil {
		t.Fatalf("EditTicket failed: %v", err)
	}

	if len(c.CreatedTickets) != 2 {
		t.Fatalf("expected 2 created tickets, got %d", len(c.CreatedTickets))
	}

	if c.CreatedTickets[0].GetDescription() != "Task A" {
		t.Errorf("expected first child description 'Task A', got %q", c.CreatedTickets[0].GetDescription())
	}

	if c.CreatedTickets[1].GetDescription() != "Task B" {
		t.Errorf("expected second child description 'Task B', got %q", c.CreatedTickets[1].GetDescription())
	}

	// New children should have order values
	if c.CreatedTickets[0].Order == nil {
		t.Error("expected first child to have order value")
	}

	if c.CreatedTickets[1].Order == nil {
		t.Error("expected second child to have order value")
	}

	if c.CreatedTickets[0].Order != nil && c.CreatedTickets[1].Order != nil {
		if *c.CreatedTickets[0].Order >= *c.CreatedTickets[1].Order {
			t.Errorf("expected first child order < second, got %f >= %f",
				*c.CreatedTickets[0].Order, *c.CreatedTickets[1].Order)
		}
	}
}
```

- [ ] **Step 3: Add test for reordering existing children**

```go
func TestEditTicketReordersExistingChildren(t *testing.T) {
	t.Parallel()

	parentID := "1"
	order1 := float64(1.0)
	order2 := float64(2.0)

	parent := &api.Ticket{
		Id:          "1",
		Description: "Parent ticket",
	}
	child1 := &api.Ticket{
		Id:          "019632ab-1234-7000-8000-000000000001",
		Description: "First child",
		ParentId:    &parentID,
		Order:       &order1,
	}
	child2 := &api.Ticket{
		Id:          "019632ab-5678-7000-8000-000000000002",
		Description: "Second child",
		ParentId:    &parentID,
		Order:       &order2,
	}

	c := newTestEditClient(parent, child1, child2)
	u := testhelper.NewReturner()

	// Reverse the order of children
	editedYAML := []byte("description: Parent ticket\nnotes: \"\"\nparent_id: null\npriority: null\ndays_in_week: 0\nstart_time: \"\"\ndue_date: \"\"\nclosed_at: \"\"\nchild_tickets:\n- \"019632ab: Second child\"\n- \"019632ab: First child\"\ntimes: []\namounts: []\n")
	u.SetEditQueue(editedYAML)

	if err := tickets.EditTicket(c, u, "1"); err != nil {
		t.Fatalf("EditTicket failed: %v", err)
	}

	// Should have updated at least one child's order (plus the parent ticket update)
	if len(c.UpdatedTickets) == 0 {
		t.Error("expected at least one order update")
	}
}
```

Note: the `TestTicketClient` needs to be updated to track updated tickets. Add an `UpdatedTickets` field:

In `slowmo/tickets/ticket_test.go`, update the `TestTicketClient`:

```go
type TestTicketClient struct {
	Error          error
	Tickets        []*api.Ticket
	CreatedTickets []*api.Ticket
	UpdatedTickets []*api.Ticket
	ReorderedIDs   []string
	ClearedIDs     []string
}

func (c *TestTicketClient) UpdateTicket(t *api.Ticket) error {
	c.UpdatedTickets = append(c.UpdatedTickets, t)
	return c.Error
}
```

- [ ] **Step 4: Add test for new child interspersed with existing**

```go
func TestEditTicketNewChildBetweenExisting(t *testing.T) {
	t.Parallel()

	parentID := "1"
	order1 := float64(1.0)
	order2 := float64(2.0)

	parent := &api.Ticket{
		Id:          "1",
		Description: "Parent ticket",
	}
	child1 := &api.Ticket{
		Id:          "019632ab-1234-7000-8000-000000000001",
		Description: "First child",
		ParentId:    &parentID,
		Order:       &order1,
	}
	child2 := &api.Ticket{
		Id:          "019632ab-5678-7000-8000-000000000002",
		Description: "Second child",
		ParentId:    &parentID,
		Order:       &order2,
	}

	c := newTestEditClient(parent, child1, child2)
	u := testhelper.NewReturner()

	// Insert new child between existing ones
	editedYAML := []byte("description: Parent ticket\nnotes: \"\"\nparent_id: null\npriority: null\ndays_in_week: 0\nstart_time: \"\"\ndue_date: \"\"\nclosed_at: \"\"\nchild_tickets:\n- \"019632ab: First child\"\n- \"New middle child\"\n- \"019632ab: Second child\"\ntimes: []\namounts: []\n")
	u.SetEditQueue(editedYAML)

	if err := tickets.EditTicket(c, u, "1"); err != nil {
		t.Fatalf("EditTicket failed: %v", err)
	}

	// New child should be created with order between 1.0 and 2.0
	if len(c.CreatedTickets) != 1 {
		t.Fatalf("expected 1 created ticket, got %d", len(c.CreatedTickets))
	}

	if c.CreatedTickets[0].GetDescription() != "New middle child" {
		t.Errorf("expected 'New middle child', got %q", c.CreatedTickets[0].GetDescription())
	}

	if c.CreatedTickets[0].Order == nil {
		t.Fatal("expected new child to have order value")
	}

	if *c.CreatedTickets[0].Order != 1.5 {
		t.Errorf("expected order 1.5 (between 1.0 and 2.0), got %f", *c.CreatedTickets[0].Order)
	}
}
```

- [ ] **Step 5: Add test for missing existing child (validation error)**

```go
func TestEditTicketMissingExistingChildRejected(t *testing.T) {
	t.Parallel()

	parentID := "1"

	parent := &api.Ticket{
		Id:          "1",
		Description: "Parent ticket",
	}
	child1 := &api.Ticket{
		Id:          "019632ab-1234-7000-8000-000000000001",
		Description: "First child",
		ParentId:    &parentID,
	}

	c := newTestEditClient(parent, child1)
	u := testhelper.NewReturner()

	// Missing child1 from the list — should re-prompt
	invalidYAML := []byte("description: Parent ticket\nnotes: \"\"\nparent_id: null\npriority: null\ndays_in_week: 0\nstart_time: \"\"\ndue_date: \"\"\nclosed_at: \"\"\nchild_tickets: []\ntimes: []\namounts: []\n")
	u.SetEditQueue(invalidYAML, []byte(""))

	if err := tickets.EditTicket(c, u, "1"); err != nil {
		t.Fatalf("EditTicket should abort gracefully on empty file: %v", err)
	}
}
```

- [ ] **Step 6: Update other existing tests**

Update `TestEditTicketEmptyChildTicketsList` — when there are no existing children, an empty list is valid:

```go
func TestEditTicketEmptyChildTicketsList(t *testing.T) {
	t.Parallel()

	original := &api.Ticket{
		Id:          "1",
		Description: "Parent ticket",
	}

	c := newTestEditClient(original)
	u := testhelper.NewReturner()

	editedYAML := []byte("description: Parent ticket\nnotes: \"\"\nparent_id: null\npriority: null\ndays_in_week: 0\nstart_time: \"\"\ndue_date: \"\"\nclosed_at: \"\"\nchild_tickets: []\ntimes: []\namounts: []\n")
	u.SetEditQueue(editedYAML)

	if err := tickets.EditTicket(c, u, "1"); err != nil {
		t.Fatalf("EditTicket failed: %v", err)
	}

	if len(c.CreatedTickets) != 0 {
		t.Fatalf("expected 0 created tickets, got %d", len(c.CreatedTickets))
	}
}
```

Update other tests as needed to match the new `priority: null` format (since `priority` is `*int64`, YAML marshals nil as `null` not `0`). Review each test's YAML payloads and ensure they match the struct serialization.

- [ ] **Step 7: Run all tests**

Run: `just test`
Expected: all tests pass

- [ ] **Step 8: Commit**

```bash
git add slowmo/tickets/edit_ticket_test.go slowmo/tickets/ticket_test.go
git commit -m "update edit ticket tests for child ordering"
```

---

### Task 10: Final Verification

- [ ] **Step 1: Run full test suite**

Run: `just test`
Expected: all tests pass

- [ ] **Step 2: Run linter**

Run: `just lint`
Expected: no new lint issues

- [ ] **Step 3: Format code**

Run: `just format`

- [ ] **Step 4: Final commit if formatting changed anything**

```bash
git add -A
git diff --cached --quiet || git commit -m "format code"
```
