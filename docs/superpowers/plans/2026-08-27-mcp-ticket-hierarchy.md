# Ticket-hierarchy MCP affordances — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Expose the ticket parent/child hierarchy through the MCP tools — parent id in list/find text lines, parent scoping on `list_tickets`, children + ancestor chain on `get_ticket`, and a clean client-facing cycle error.

**Architecture:** All hierarchy work is in-memory over the full ticket set the handlers already fetch via `sess.GetTickets(ctx)` — no new RPC. Handlers stay thin by delegating to pure builder functions (`buildListResult`, `buildGetResult`) that take `[]*api.Ticket` and are unit-testable without a live session. One small server-side error mapping in `api/ticket_handler.go` turns the existing (already-enforced) cycle rejection into an `invalid_input` for MCP clients.

**Tech Stack:** Go 1.26, `github.com/modelcontextprotocol/go-sdk/mcp`, `google.golang.org/grpc/{codes,status}`, gRPC-generated `api.Ticket`. Tests are standard `go test` (`package mcpserver_test` external + `package api` white-box). Build/lint via `just test` / `just lint`.

**Reference spec:** `docs/superpowers/specs/2026-08-27-mcp-ticket-hierarchy-design.md`

**House-style notes for the implementer:**
- Every function takes `ctx context.Context` first and checks every returned error (repo convention). The pure helpers here are the exception the codebase already makes for tiny pure projections (cf. `ticketToListItem`, `filterTickets`) — they take no ctx because they do no I/O; keep them that way to match `tickets.go`.
- Pointers to literals use the Go 1.26 `new(expr)` builtin (see `new(true)` at `tickets.go:363`, `i64` helper in tests).
- External tests reach unexported symbols through thin wrappers in `internal/mcpserver/export_test.go`.
- Run a single test with `just test -run TestName ./internal/mcpserver/...`.

---

## File Structure

- **Modify** `internal/mcpserver/tickets.go` — all MCP-side hierarchy logic:
  - `formatTicketList` gains a `parent=<uuid>` token (Task 1).
  - `structuralSubset` + `descendantsOf` — parent/roots/descendants selection + validation (Task 2).
  - `ListTicketsInput` new fields, `buildListResult`, thin `listTicketsHandler`, tool description (Task 3).
  - `TicketRef` type, `ticketStatus`, `directChildren`, `ancestorChain` (Task 4).
  - `GetTicketOutput` new fields, `formatTicketContext`, `buildGetResult`, thin `getTicketHandler` (Task 5).
- **Modify** `internal/mcpserver/export_test.go` — test wrappers for the new unexported functions (Tasks 2–5).
- **Create** `internal/mcpserver/hierarchy_test.go` — tests for the new selection/projection/builder functions (Tasks 2–5).
- **Modify** `internal/mcpserver/tickets_test.go` — one assertion added for the `parent=` token (Task 1).
- **Modify** `api/ticket_handler.go` — `mapUpdateTicketError`, wired into `UpdateTicket` (Task 6).
- **Modify** `api/ticket_handler_test.go` — unit test for `mapUpdateTicketError` (Task 6).
- **Modify** the spec file — flip Status to Implemented (Task 7).

---

## Task 1: `parent=` token in the list/find text line (#1)

**Files:**
- Modify: `internal/mcpserver/tickets.go:108-128` (`formatTicketList`)
- Test: `internal/mcpserver/tickets_test.go` (add one test function)

- [ ] **Step 1: Write the failing test**

Add to `internal/mcpserver/tickets_test.go`:

```go
func TestFormatTicketList_ParentToken(t *testing.T) {
	t.Parallel()

	items := []mcpserver.TicketListItem{
		{ID: "root-id", Description: "root", Priority: i64(1)},
		{ID: "child-id", Description: "child", Priority: i64(2), ParentID: "root-id"},
	}

	out := mcpserver.FormatTicketList(items)

	// Root line carries no parent token.
	if !strings.Contains(out, "P1\troot-id\troot\n") {
		t.Errorf("root line missing or has unexpected token:\n%s", out)
	}
	// Child line ends with parent=<full parent id>, joinable to the root row.
	if !strings.Contains(out, "P2\tchild-id\tchild\tparent=root-id") {
		t.Errorf("child line missing parent token:\n%s", out)
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `just test -run TestFormatTicketList_ParentToken ./internal/mcpserver/...`
Expected: FAIL — the child line currently has no `parent=` token.

- [ ] **Step 3: Implement the token**

Replace the loop body in `formatTicketList` (`internal/mcpserver/tickets.go`) so it appends the parent token only when present:

```go
	for i := range items {
		it := &items[i]

		prio := "P-"
		if it.Priority != nil {
			prio = fmt.Sprintf("P%d", *it.Priority)
		}

		if it.ParentID != "" {
			fmt.Fprintf(&b, "%s\t%s\t%s\tparent=%s\n", prio, it.ID, it.Description, it.ParentID)
		} else {
			fmt.Fprintf(&b, "%s\t%s\t%s\n", prio, it.ID, it.Description)
		}
	}
```

- [ ] **Step 4: Run test to verify it passes**

Run: `just test -run TestFormatTicketList ./internal/mcpserver/...`
Expected: PASS (both `TestFormatTicketList_ParentToken` and any existing `TestFormatTicketList*`).

- [ ] **Step 5: Commit**

```bash
git add internal/mcpserver/tickets.go internal/mcpserver/tickets_test.go
git commit -m "feat(mcp): emit parent= token in ticket list/find text lines"
```

---

## Task 2: `structuralSubset` selection + validation (#2, pure)

**Files:**
- Modify: `internal/mcpserver/tickets.go` (add `structuralSubset`, `descendantsOf` near `filterTickets`, ~line 625)
- Modify: `internal/mcpserver/export_test.go` (add `StructuralSubset` wrapper)
- Test: `internal/mcpserver/hierarchy_test.go` (new file)

- [ ] **Step 1: Write the failing test**

Create `internal/mcpserver/hierarchy_test.go`:

```go
package mcpserver_test

import (
	"testing"

	"git.sr.ht/~mr_mattr/slowmonster/api"
	"git.sr.ht/~mr_mattr/slowmonster/internal/mcpserver"
)

// forest returns a small hierarchy:
//   root1 (no parent)
//     child1a -> root1
//       grand1a1 -> child1a
//     child1b -> root1
//   root2 (no parent)
func forest() []*api.Ticket {
	return []*api.Ticket{
		{Id: "root1", Description: "root one", CreatedAt: 1, UpdatedAt: 1},
		{Id: "child1a", Description: "child a", ParentId: new("root1"), CreatedAt: 1, UpdatedAt: 1},
		{Id: "grand1a1", Description: "grandchild", ParentId: new("child1a"), CreatedAt: 1, UpdatedAt: 1},
		{Id: "child1b", Description: "child b", ParentId: new("root1"), CreatedAt: 1, UpdatedAt: 1},
		{Id: "root2", Description: "root two", CreatedAt: 1, UpdatedAt: 1},
	}
}

func ids(ts []*api.Ticket) map[string]bool {
	m := make(map[string]bool, len(ts))
	for _, t := range ts {
		m[t.GetId()] = true
	}
	return m
}

func TestStructuralSubset(t *testing.T) {
	t.Parallel()

	all := forest()

	t.Run("no filter returns all", func(t *testing.T) {
		t.Parallel()
		got, err := mcpserver.StructuralSubset(all, "", false, false)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(got) != len(all) {
			t.Fatalf("want %d, got %d", len(all), len(got))
		}
	})

	t.Run("roots_only", func(t *testing.T) {
		t.Parallel()
		got, err := mcpserver.StructuralSubset(all, "", true, false)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if m := ids(got); len(m) != 2 || !m["root1"] || !m["root2"] {
			t.Fatalf("roots = %v, want root1+root2", m)
		}
	})

	t.Run("direct children", func(t *testing.T) {
		t.Parallel()
		got, err := mcpserver.StructuralSubset(all, "root1", false, false)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if m := ids(got); len(m) != 2 || !m["child1a"] || !m["child1b"] {
			t.Fatalf("children = %v, want child1a+child1b (not grand1a1)", m)
		}
	})

	t.Run("descendants subtree excludes the parent", func(t *testing.T) {
		t.Parallel()
		got, err := mcpserver.StructuralSubset(all, "root1", false, true)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		m := ids(got)
		if len(m) != 3 || !m["child1a"] || !m["child1b"] || !m["grand1a1"] {
			t.Fatalf("subtree = %v, want child1a+child1b+grand1a1", m)
		}
		if m["root1"] {
			t.Fatalf("subtree must not include the parent itself")
		}
	})

	t.Run("unknown parent_id -> not_found", func(t *testing.T) {
		t.Parallel()
		_, err := mcpserver.StructuralSubset(all, "nope", false, false)
		assertMCPError(t, err, "not_found")
	})

	t.Run("parent_id + roots_only -> invalid_input", func(t *testing.T) {
		t.Parallel()
		_, err := mcpserver.StructuralSubset(all, "root1", true, false)
		assertMCPError(t, err, "invalid_input")
	})

	t.Run("descendants without parent_id -> invalid_input", func(t *testing.T) {
		t.Parallel()
		_, err := mcpserver.StructuralSubset(all, "", false, true)
		assertMCPError(t, err, "invalid_input")
	})
}

// assertMCPError fails unless err is a *mcpserver.Error with the given Code.
func assertMCPError(t *testing.T, err error, wantCode string) {
	t.Helper()
	if err == nil {
		t.Fatalf("want error code %q, got nil", wantCode)
	}
	var mcpErr *mcpserver.Error
	if !errorsAs(err, &mcpErr) {
		t.Fatalf("error %v is not *mcpserver.Error", err)
	}
	if mcpErr.Code != wantCode {
		t.Fatalf("error code = %q, want %q", mcpErr.Code, wantCode)
	}
}
```

Add the import and helper for `errors.As` at the top of the file (kept local so the test file is self-contained):

```go
import (
	"errors"
	"testing"

	"git.sr.ht/~mr_mattr/slowmonster/api"
	"git.sr.ht/~mr_mattr/slowmonster/internal/mcpserver"
)

func errorsAs(err error, target any) bool { return errors.As(err, target) }
```

(Replace the earlier import block with this combined one — the file has a single import block.)

- [ ] **Step 2: Add the export wrapper**

Add to `internal/mcpserver/export_test.go`:

```go
// StructuralSubset exposes structuralSubset for external tests.
func StructuralSubset(all []*api.Ticket, parentID string, rootsOnly, descendants bool) ([]*api.Ticket, error) {
	return structuralSubset(all, parentID, rootsOnly, descendants)
}
```

- [ ] **Step 3: Run test to verify it fails**

Run: `just test -run TestStructuralSubset ./internal/mcpserver/...`
Expected: FAIL to compile — `structuralSubset` is undefined.

- [ ] **Step 4: Implement `structuralSubset` and `descendantsOf`**

Add to `internal/mcpserver/tickets.go` (near `filterTickets`, ~line 625):

```go
// structuralSubset selects tickets by hierarchy position, before any
// visibility/priority filtering. With neither parentID nor rootsOnly it returns
// all tickets unchanged. It returns an *Error (invalid_input / not_found) on
// invalid or unresolvable input so the handler can surface it directly.
func structuralSubset(all []*api.Ticket, parentID string, rootsOnly, descendants bool) ([]*api.Ticket, error) {
	if parentID != "" && rootsOnly {
		return nil, &Error{Code: "invalid_input", Message: "parent_id and roots_only are mutually exclusive"}
	}

	if descendants && parentID == "" {
		return nil, &Error{Code: "invalid_input", Message: "descendants requires parent_id"}
	}

	if rootsOnly {
		out := make([]*api.Ticket, 0, len(all))
		for _, t := range all {
			if t.ParentId == nil {
				out = append(out, t)
			}
		}

		return out, nil
	}

	if parentID == "" {
		return all, nil
	}

	found := false
	for _, t := range all {
		if t.GetId() == parentID {
			found = true

			break
		}
	}

	if !found {
		return nil, &Error{Code: "not_found", Message: "no ticket with id " + parentID}
	}

	if descendants {
		return descendantsOf(all, parentID), nil
	}

	out := make([]*api.Ticket, 0)
	for _, t := range all {
		if t.ParentId != nil && t.GetParentId() == parentID {
			out = append(out, t)
		}
	}

	return out, nil
}

// descendantsOf returns every transitive descendant of parentID (excluding
// parentID itself). The server guarantees an acyclic hierarchy; the seen set is
// defensive against malformed data so a bad cycle cannot loop forever.
func descendantsOf(all []*api.Ticket, parentID string) []*api.Ticket {
	childrenByParent := make(map[string][]*api.Ticket)
	for _, t := range all {
		if t.ParentId != nil {
			pid := t.GetParentId()
			childrenByParent[pid] = append(childrenByParent[pid], t)
		}
	}

	var out []*api.Ticket

	seen := map[string]bool{parentID: true}
	queue := append([]*api.Ticket(nil), childrenByParent[parentID]...)

	for len(queue) > 0 {
		t := queue[0]
		queue = queue[1:]

		if seen[t.GetId()] {
			continue
		}

		seen[t.GetId()] = true
		out = append(out, t)
		queue = append(queue, childrenByParent[t.GetId()]...)
	}

	return out
}
```

- [ ] **Step 5: Run test to verify it passes**

Run: `just test -run TestStructuralSubset ./internal/mcpserver/...`
Expected: PASS (all sub-tests).

- [ ] **Step 6: Commit**

```bash
git add internal/mcpserver/tickets.go internal/mcpserver/export_test.go internal/mcpserver/hierarchy_test.go
git commit -m "feat(mcp): add structuralSubset for parent/roots/descendants selection"
```

---

## Task 3: wire `list_tickets` parent scoping (#2, handler)

**Files:**
- Modify: `internal/mcpserver/tickets.go:183-187` (`ListTicketsInput`), `:314-317` (tool registration/description), `:367-387` (`listTicketsHandler`); add `buildListResult`
- Modify: `internal/mcpserver/export_test.go` (add `BuildListResult` wrapper)
- Test: `internal/mcpserver/hierarchy_test.go` (add `TestBuildListResult`)

- [ ] **Step 1: Write the failing test**

Add to `internal/mcpserver/hierarchy_test.go`:

```go
func TestBuildListResult(t *testing.T) {
	t.Parallel()

	all := forest()

	t.Run("descendants respect include_closed default (open only)", func(t *testing.T) {
		t.Parallel()

		// Close grand1a1 so the default visibility filter drops it.
		all := forest()
		for _, tk := range all {
			if tk.GetId() == "grand1a1" {
				tk.ClosedAt = i64(99)
			}
		}

		in := mcpserver.ListTicketsInput{ParentID: "root1", Descendants: true}
		_, out, err := mcpserver.BuildListResult(all, in)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		got := map[string]bool{}
		for _, it := range out.Tickets {
			got[it.ID] = true
		}
		if len(got) != 2 || !got["child1a"] || !got["child1b"] {
			t.Fatalf("subtree (open-only) = %v, want child1a+child1b", got)
		}
	})

	t.Run("descendants with include_closed keeps closed", func(t *testing.T) {
		t.Parallel()

		all := forest()
		for _, tk := range all {
			if tk.GetId() == "grand1a1" {
				tk.ClosedAt = i64(99)
			}
		}

		in := mcpserver.ListTicketsInput{ParentID: "root1", Descendants: true, IncludeClosed: true}
		_, out, err := mcpserver.BuildListResult(all, in)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(out.Tickets) != 3 {
			t.Fatalf("want 3 with include_closed, got %d", len(out.Tickets))
		}
	})

	t.Run("validation error propagates", func(t *testing.T) {
		t.Parallel()
		_, _, err := mcpserver.BuildListResult(all, mcpserver.ListTicketsInput{ParentID: "root1", RootsOnly: true})
		assertMCPError(t, err, "invalid_input")
	})
}
```

- [ ] **Step 2: Add the export wrapper**

Add to `internal/mcpserver/export_test.go`:

```go
// BuildListResult exposes buildListResult for external tests.
func BuildListResult(all []*api.Ticket, in ListTicketsInput) (*mcp.CallToolResult, ListTicketsOutput, error) {
	return buildListResult(all, in)
}
```

- [ ] **Step 3: Run test to verify it fails**

Run: `just test -run TestBuildListResult ./internal/mcpserver/...`
Expected: FAIL to compile — `buildListResult` and the new `ListTicketsInput` fields are undefined.

- [ ] **Step 4: Add input fields, `buildListResult`, and thin the handler**

Replace `ListTicketsInput` (`internal/mcpserver/tickets.go:183-187`):

```go
// ListTicketsInput is the input for list_tickets.
type ListTicketsInput struct {
	Priority         *int64 `json:"priority,omitempty"          jsonschema:"if set, return only tickets whose priority exactly equals this value"`
	ParentID         string `json:"parent_id,omitempty"         jsonschema:"if set, restrict to children of this ticket UUID (or its whole subtree when descendants=true); mutually exclusive with roots_only"`
	RootsOnly        bool   `json:"roots_only,omitempty"        jsonschema:"restrict to top-level tickets that have no parent; mutually exclusive with parent_id"`
	Descendants      bool   `json:"descendants,omitempty"       jsonschema:"with parent_id, return the whole transitive subtree instead of only direct children"`
	IncludeCompleted bool   `json:"include_completed,omitempty" jsonschema:"include completed tickets"`
	IncludeClosed    bool   `json:"include_closed,omitempty"    jsonschema:"include closed tickets"`
}
```

Add `buildListResult` next to `listTicketsHandler` (`internal/mcpserver/tickets.go`, ~line 367):

```go
// buildListResult applies structural selection then visibility/priority
// filtering to the full ticket set, producing the list_tickets result. Split
// from the handler so it is testable without a live session.
func buildListResult(all []*api.Ticket, in ListTicketsInput) (*mcp.CallToolResult, ListTicketsOutput, error) {
	subset, err := structuralSubset(all, in.ParentID, in.RootsOnly, in.Descendants)
	if err != nil {
		return nil, ListTicketsOutput{}, err
	}

	out := ListTicketsOutput{Tickets: filterTickets(subset, in.IncludeCompleted, in.IncludeClosed, in.Priority)}

	return summaryResult(formatTicketList(out.Tickets)), out, nil
}
```

Replace the body of `listTicketsHandler` (`internal/mcpserver/tickets.go:367-387`) so it delegates:

```go
func listTicketsHandler(getSession getSessionFunc) func(context.Context, *mcp.CallToolRequest, ListTicketsInput) (*mcp.CallToolResult, ListTicketsOutput, error) {
	return func(ctx context.Context, _ *mcp.CallToolRequest, in ListTicketsInput) (*mcp.CallToolResult, ListTicketsOutput, error) {
		if err := requireScope(ctx, "slowmo.read"); err != nil {
			return nil, ListTicketsOutput{}, err
		}

		sess, err := getSession(ctx)
		if err != nil {
			return nil, ListTicketsOutput{}, internalErr(err)
		}

		tickets, err := sess.GetTickets(ctx)
		if err != nil {
			return nil, ListTicketsOutput{}, GRPCStatusToMCPError(err)
		}

		return buildListResult(tickets, in)
	}
}
```

Update the `list_tickets` tool description (`internal/mcpserver/tickets.go:314-317`) to mention the new scoping:

```go
	mcp.AddTool(s, &mcp.Tool{
		Name:        "list_tickets",
		Description: "List tickets for the authenticated user. By default returns only open + uncompleted tickets. Pass `priority` to return only tickets at that exact priority. Scope by hierarchy with `parent_id` (direct children, or the whole subtree with `descendants: true`) or `roots_only` (top-level tickets); `parent_id` and `roots_only` are mutually exclusive. `include_closed` / `include_completed` widen visibility. Notes are omitted from list results — fetch a ticket's notes with get_ticket.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true},
	}, listTicketsHandler(getSession))
```

- [ ] **Step 5: Run test to verify it passes**

Run: `just test -run 'TestBuildListResult|TestRegisterTicketTools_SchemaGen' ./internal/mcpserver/...`
Expected: PASS — the builder tests pass and the schema still generates with the new input fields.

- [ ] **Step 6: Commit**

```bash
git add internal/mcpserver/tickets.go internal/mcpserver/export_test.go internal/mcpserver/hierarchy_test.go
git commit -m "feat(mcp): scope list_tickets by parent_id/roots_only/descendants"
```

---

## Task 4: children + ancestor projections (#4, pure)

**Files:**
- Modify: `internal/mcpserver/tickets.go` (add `TicketRef`, `ticketStatus`, `directChildren`, `ancestorChain`)
- Modify: `internal/mcpserver/export_test.go` (add `DirectChildren`, `AncestorChain` wrappers)
- Test: `internal/mcpserver/hierarchy_test.go` (add `TestDirectChildren`, `TestAncestorChain`)

- [ ] **Step 1: Write the failing test**

Add to `internal/mcpserver/hierarchy_test.go`:

```go
func TestDirectChildren(t *testing.T) {
	t.Parallel()

	all := forest()
	// Mark child1b done so its status marker is exercised.
	for _, tk := range all {
		if tk.GetId() == "child1b" {
			tk.CompletedAt = i64(99)
		}
	}

	got := mcpserver.DirectChildren(all, "root1")
	if len(got) != 2 {
		t.Fatalf("want 2 direct children, got %d: %+v", len(got), got)
	}

	byID := map[string]mcpserver.TicketRef{}
	for _, r := range got {
		byID[r.ID] = r
	}
	if byID["child1a"].Status != "" {
		t.Errorf("child1a status = %q, want open (empty)", byID["child1a"].Status)
	}
	if byID["child1b"].Status != "done" {
		t.Errorf("child1b status = %q, want done", byID["child1b"].Status)
	}
}

func TestAncestorChain(t *testing.T) {
	t.Parallel()

	all := forest()

	// grand1a1's chain is root1 -> child1a (root first, parent last).
	got := mcpserver.AncestorChain(all, "grand1a1")
	if len(got) != 2 {
		t.Fatalf("want 2 ancestors, got %d: %+v", len(got), got)
	}
	if got[0].ID != "root1" || got[1].ID != "child1a" {
		t.Fatalf("ancestor order = [%s, %s], want [root1, child1a]", got[0].ID, got[1].ID)
	}

	// A root has no ancestors.
	if got := mcpserver.AncestorChain(all, "root1"); len(got) != 0 {
		t.Fatalf("root ancestors = %v, want empty", got)
	}
}
```

- [ ] **Step 2: Add the export wrappers**

Add to `internal/mcpserver/export_test.go`:

```go
// DirectChildren exposes directChildren for external tests.
func DirectChildren(all []*api.Ticket, id string) []TicketRef { return directChildren(all, id) }

// AncestorChain exposes ancestorChain for external tests.
func AncestorChain(all []*api.Ticket, id string) []TicketRef { return ancestorChain(all, id) }
```

- [ ] **Step 3: Run test to verify it fails**

Run: `just test -run 'TestDirectChildren|TestAncestorChain' ./internal/mcpserver/...`
Expected: FAIL to compile — `directChildren`, `ancestorChain`, `TicketRef` undefined.

- [ ] **Step 4: Implement the projections**

Add to `internal/mcpserver/tickets.go` (after `TicketListItem`, near line 102):

```go
// TicketRef is a compact reference to a ticket used in hierarchy context
// (get_ticket's children and ancestors). Status is "", "closed", or "done".
type TicketRef struct {
	ID          string `json:"id"`
	Description string `json:"description"`
	Status      string `json:"status,omitempty"`
}

// ticketStatus reports the lifecycle marker for a ticket: "closed" (closed_at
// set), "done" (completed_at set), or "" for an open ticket. Closed wins over
// completed if both are somehow set.
func ticketStatus(t *api.Ticket) string {
	if t.ClosedAt != nil && t.GetClosedAt() != 0 {
		return "closed"
	}

	if t.CompletedAt != nil && t.GetCompletedAt() != 0 {
		return "done"
	}

	return ""
}

// directChildren returns the immediate children of id, all statuses, in the
// order they appear in all.
func directChildren(all []*api.Ticket, id string) []TicketRef {
	var out []TicketRef

	for _, t := range all {
		if t.ParentId != nil && t.GetParentId() == id {
			out = append(out, TicketRef{ID: t.GetId(), Description: t.GetDescription(), Status: ticketStatus(t)})
		}
	}

	return out
}

// ancestorChain returns id's ancestors ordered root -> ... -> immediate parent.
// Empty for a root ticket. The seen set is defensive against malformed cycles.
func ancestorChain(all []*api.Ticket, id string) []TicketRef {
	byID := make(map[string]*api.Ticket, len(all))
	for _, t := range all {
		byID[t.GetId()] = t
	}

	var chain []TicketRef

	seen := map[string]bool{}
	cur, ok := byID[id]

	for ok && cur.ParentId != nil {
		pid := cur.GetParentId()
		if seen[pid] {
			break
		}

		seen[pid] = true

		p, found := byID[pid]
		if !found {
			break
		}

		// Prepend so the result stays root-first.
		chain = append([]TicketRef{{ID: p.GetId(), Description: p.GetDescription(), Status: ticketStatus(p)}}, chain...)
		cur = p
	}

	return chain
}
```

- [ ] **Step 5: Run test to verify it passes**

Run: `just test -run 'TestDirectChildren|TestAncestorChain' ./internal/mcpserver/...`
Expected: PASS.

- [ ] **Step 6: Commit**

```bash
git add internal/mcpserver/tickets.go internal/mcpserver/export_test.go internal/mcpserver/hierarchy_test.go
git commit -m "feat(mcp): add directChildren and ancestorChain projections"
```

---

## Task 5: `get_ticket` returns children + ancestors (#4, handler)

**Files:**
- Modify: `internal/mcpserver/tickets.go:214-217` (`GetTicketOutput`); add `formatTicketContext`, `buildGetResult`; thin `getTicketHandler` (`:422-448`)
- Modify: `internal/mcpserver/export_test.go` (add `BuildGetResult` wrapper)
- Test: `internal/mcpserver/hierarchy_test.go` (add `TestBuildGetResult`)

- [ ] **Step 1: Write the failing test**

Add to `internal/mcpserver/hierarchy_test.go`:

```go
func TestBuildGetResult(t *testing.T) {
	t.Parallel()

	all := forest()

	t.Run("mid-tree ticket carries children and ancestors", func(t *testing.T) {
		t.Parallel()

		res, out, err := mcpserver.BuildGetResult(all, "child1a")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		if out.Ticket.ID != "child1a" {
			t.Fatalf("ticket id = %q, want child1a", out.Ticket.ID)
		}
		if len(out.Children) != 1 || out.Children[0].ID != "grand1a1" {
			t.Fatalf("children = %+v, want [grand1a1]", out.Children)
		}
		if len(out.Ancestors) != 1 || out.Ancestors[0].ID != "root1" {
			t.Fatalf("ancestors = %+v, want [root1]", out.Ancestors)
		}

		// Text Content renders both sections.
		text := res.Content[0].(*mcp.TextContent).Text
		if !strings.Contains(text, "ancestors:") || !strings.Contains(text, "children:") {
			t.Fatalf("text missing hierarchy sections:\n%s", text)
		}
	})

	t.Run("root ticket has empty ancestors", func(t *testing.T) {
		t.Parallel()

		_, out, err := mcpserver.BuildGetResult(all, "root1")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(out.Ancestors) != 0 {
			t.Fatalf("root ancestors = %+v, want empty", out.Ancestors)
		}
		if len(out.Children) != 2 {
			t.Fatalf("root children = %d, want 2", len(out.Children))
		}
	})

	t.Run("unknown id -> not_found", func(t *testing.T) {
		t.Parallel()
		_, _, err := mcpserver.BuildGetResult(all, "nope")
		assertMCPError(t, err, "not_found")
	})
}
```

Add `"strings"` and `"github.com/modelcontextprotocol/go-sdk/mcp"` to the `hierarchy_test.go` import block (needed for `strings.Contains` and the `*mcp.TextContent` type assertion). By this task the block is: `errors`, `strings`, `testing`, `github.com/modelcontextprotocol/go-sdk/mcp`, `git.sr.ht/~mr_mattr/slowmonster/api`, `git.sr.ht/~mr_mattr/slowmonster/internal/mcpserver`.

- [ ] **Step 2: Add the export wrapper**

Add to `internal/mcpserver/export_test.go`:

```go
// BuildGetResult exposes buildGetResult for external tests.
func BuildGetResult(all []*api.Ticket, id string) (*mcp.CallToolResult, GetTicketOutput, error) {
	return buildGetResult(all, id)
}
```

- [ ] **Step 3: Run test to verify it fails**

Run: `just test -run TestBuildGetResult ./internal/mcpserver/...`
Expected: FAIL to compile — `buildGetResult` and the new `GetTicketOutput` fields are undefined.

- [ ] **Step 4: Extend output, add formatter + builder, thin the handler**

Replace `GetTicketOutput` (`internal/mcpserver/tickets.go:214-217`):

```go
// GetTicketOutput is the output for get_ticket. Children are the ticket's direct
// children; Ancestors is the chain root -> ... -> immediate parent.
type GetTicketOutput struct {
	Ticket    TicketDTO   `json:"ticket"`
	Children  []TicketRef `json:"children"`
	Ancestors []TicketRef `json:"ancestors"`
}
```

Add the context formatter near `formatTicketDetail` (`internal/mcpserver/tickets.go`, ~line 162):

```go
// formatTicketContext renders the ancestors and children sections appended to
// get_ticket's text Content. Returns "" when both are empty.
func formatTicketContext(children, ancestors []TicketRef) string {
	if len(children) == 0 && len(ancestors) == 0 {
		return ""
	}

	var b strings.Builder

	if len(ancestors) > 0 {
		b.WriteString("ancestors:\n")

		for _, a := range ancestors {
			writeTicketRefLine(&b, a)
		}
	}

	if len(children) > 0 {
		b.WriteString("children:\n")

		for _, c := range children {
			writeTicketRefLine(&b, c)
		}
	}

	return strings.TrimRight(b.String(), "\n")
}

// writeTicketRefLine renders one indented TicketRef line, appending a [status]
// marker only when the ticket is not open.
func writeTicketRefLine(b *strings.Builder, r TicketRef) {
	if r.Status != "" {
		fmt.Fprintf(b, "  %s\t%s\t[%s]\n", r.ID, r.Description, r.Status)
	} else {
		fmt.Fprintf(b, "  %s\t%s\n", r.ID, r.Description)
	}
}
```

Add `buildGetResult` next to `getTicketHandler` (`internal/mcpserver/tickets.go`, ~line 422):

```go
// buildGetResult finds a ticket by id and assembles its detail plus hierarchy
// context (children + ancestor chain) from the full ticket set. Split from the
// handler so it is testable without a live session.
func buildGetResult(all []*api.Ticket, id string) (*mcp.CallToolResult, GetTicketOutput, error) {
	for _, t := range all {
		if t.GetId() != id {
			continue
		}

		d := ticketToDTO(t)
		children := directChildren(all, id)
		ancestors := ancestorChain(all, id)

		text := formatTicketDetail(&d)
		if extra := formatTicketContext(children, ancestors); extra != "" {
			text += "\n" + extra
		}

		return summaryResult(text), GetTicketOutput{Ticket: d, Children: children, Ancestors: ancestors}, nil
	}

	return nil, GetTicketOutput{}, &Error{Code: "not_found", Message: "no ticket with id " + id}
}
```

Replace the body of `getTicketHandler` (`internal/mcpserver/tickets.go:422-448`) so it delegates:

```go
func getTicketHandler(getSession getSessionFunc) func(context.Context, *mcp.CallToolRequest, GetTicketInput) (*mcp.CallToolResult, GetTicketOutput, error) {
	return func(ctx context.Context, _ *mcp.CallToolRequest, in GetTicketInput) (*mcp.CallToolResult, GetTicketOutput, error) {
		if err := requireScope(ctx, "slowmo.read"); err != nil {
			return nil, GetTicketOutput{}, err
		}

		sess, err := getSession(ctx)
		if err != nil {
			return nil, GetTicketOutput{}, internalErr(err)
		}

		all, err := sess.GetTickets(ctx)
		if err != nil {
			return nil, GetTicketOutput{}, GRPCStatusToMCPError(err)
		}

		return buildGetResult(all, in.ID)
	}
}
```

Update the `get_ticket` tool description (`internal/mcpserver/tickets.go:325-329`) to mention the added context:

```go
	mcp.AddTool(s, &mcp.Tool{
		Name:        "get_ticket",
		Description: "Return a single ticket by UUID, including its full notes, its direct children, and its ancestor chain (root to immediate parent).",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true},
	}, getTicketHandler(getSession))
```

- [ ] **Step 5: Run test to verify it passes**

Run: `just test -run 'TestBuildGetResult|TestRegisterTicketTools_SchemaGen' ./internal/mcpserver/...`
Expected: PASS.

- [ ] **Step 6: Commit**

```bash
git add internal/mcpserver/tickets.go internal/mcpserver/export_test.go internal/mcpserver/hierarchy_test.go
git commit -m "feat(mcp): get_ticket returns children and ancestor chain"
```

---

## Task 6: clean cycle error mapping (#5)

**Files:**
- Modify: `api/ticket_handler.go` (imports; add `mapUpdateTicketError`; wire into `UpdateTicket` at `:120-123`)
- Test: `api/ticket_handler_test.go` (add `TestMapUpdateTicketError`)

- [ ] **Step 1: Write the failing test**

Add to `api/ticket_handler_test.go` (white-box `package api`):

```go
func TestMapUpdateTicketError(t *testing.T) {
	t.Parallel()

	if got := mapUpdateTicketError(nil); got != nil {
		t.Fatalf("nil mapped to %v, want nil", got)
	}

	// A cycle error (even wrapped) maps to InvalidArgument.
	cyc := fmt.Errorf("updating ticket: %w", tickets.ErrCycleDetected)
	got := mapUpdateTicketError(cyc)

	st, ok := status.FromError(got)
	if !ok {
		t.Fatalf("cycle error not a gRPC status: %v", got)
	}
	if st.Code() != codes.InvalidArgument {
		t.Fatalf("cycle error code = %v, want InvalidArgument", st.Code())
	}

	// Any other error passes through unchanged.
	other := errors.New("boom")
	if got := mapUpdateTicketError(other); !errors.Is(got, other) {
		t.Fatalf("non-cycle error not passed through: %v", got)
	}
}
```

Ensure `api/ticket_handler_test.go`'s import block includes `"errors"`, `"fmt"`, `"testing"`, `"google.golang.org/grpc/codes"`, `"google.golang.org/grpc/status"`, and `"git.sr.ht/~mr_mattr/slowmonster/internal/tickets"`. Add any that are missing.

- [ ] **Step 2: Run test to verify it fails**

Run: `just test -run TestMapUpdateTicketError ./api/...`
Expected: FAIL to compile — `mapUpdateTicketError` is undefined.

- [ ] **Step 3: Implement and wire the mapping**

Add `"google.golang.org/grpc/codes"` and `"google.golang.org/grpc/status"` to the import block in `api/ticket_handler.go` (`errors` and `fmt` are already imported).

Add the helper (place it just above `func (s *Server) UpdateTicket`):

```go
// mapUpdateTicketError converts a ticket-update error into a gRPC status error
// with an appropriate code. A cycle-inducing parent change is a client error
// (InvalidArgument) rather than an opaque internal failure, so MCP clients see
// it as invalid_input. All other errors pass through unchanged.
func mapUpdateTicketError(err error) error {
	if err == nil {
		return nil
	}

	if errors.Is(err, tickets.ErrCycleDetected) {
		return status.Error(codes.InvalidArgument, err.Error())
	}

	return err
}
```

Wire it into `UpdateTicket` (`api/ticket_handler.go:120-123`) — replace the error return:

```go
	updT, err := tickets.UpdateTicket(ctx, userID, ticket)
	if err != nil {
		return &Ticket{}, mapUpdateTicketError(fmt.Errorf("updating ticket: %w", err))
	}
```

- [ ] **Step 4: Run test to verify it passes**

Run: `just test -run TestMapUpdateTicketError ./api/...`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add api/ticket_handler.go api/ticket_handler_test.go
git commit -m "feat(api): map ErrCycleDetected to InvalidArgument on UpdateTicket"
```

---

## Task 7: full verification + spec status

**Files:**
- Modify: `docs/superpowers/specs/2026-08-27-mcp-ticket-hierarchy-design.md` (Status line)

- [ ] **Step 1: Run the full package test suites (race)**

Run: `just test ./internal/mcpserver/... ./api/...`
Expected: PASS — no regressions in existing ticket/report/handler tests.

- [ ] **Step 2: Run the full test suite**

Run: `just test`
Expected: PASS across the repo.

- [ ] **Step 3: Lint**

Run: `just lint`
Expected: clean (golangci-lint + nilaway). Fix any findings (common: `fmt` unused if a step removed a format call — it is still used here; `exhaustive` on the new switch — none added).

- [ ] **Step 4: Flip the spec status**

In `docs/superpowers/specs/2026-08-27-mcp-ticket-hierarchy-design.md`, change:

```
**Status:** Approved design, ready for implementation planning
```

to:

```
**Status:** Implemented on branch mcp-ticket-hierarchy
```

- [ ] **Step 5: Commit**

```bash
git add docs/superpowers/specs/2026-08-27-mcp-ticket-hierarchy-design.md
git commit -m "docs: mark ticket-hierarchy MCP spec implemented"
```

---

## Self-review notes (for the executor)

- **#3 is intentionally absent** — transactional batch reparent is deferred by the spec; do not add a `reparent_tickets` tool in this plan.
- **Handlers stay thin**: `listTicketsHandler` / `getTicketHandler` only do scope check + session fetch + delegate to `buildListResult` / `buildGetResult`. All logic is covered by builder tests that need no live session.
- **`find_tickets` is unchanged** except that it inherits the `parent=` token from Task 1 (shared `formatTicketList`); it deliberately gains no structural filters.
- **Symbol names are consistent across tasks**: `structuralSubset`, `descendantsOf`, `buildListResult`, `TicketRef`, `ticketStatus`, `directChildren`, `ancestorChain`, `formatTicketContext`, `writeTicketRefLine`, `buildGetResult`, `mapUpdateTicketError`. Export wrappers mirror these with exported names.
