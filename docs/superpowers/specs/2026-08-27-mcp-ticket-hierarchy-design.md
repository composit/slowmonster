# Ticket-hierarchy affordances for the MCP tools

**Date:** 2026-08-27
**Branch:** `mcp-ticket-hierarchy`
**Status:** Approved design, ready for implementation planning

## Problem

Building or reasoning about the ticket tree through the MCP server currently
requires a paste-and-verify loop. The parent/child relationship exists in the
data model but is not usefully exposed through the tools that the Claude.ai
connector actually reads:

- `list_tickets` / `find_tickets` carry `parent_id` in their **structured**
  output, but the Claude.ai connector reads only the **text** `Content` block
  (see the `mcp-content-vs-structured` note), and that text block omits the
  parent. So the tree cannot be reconstructed from a list call.
- `list_tickets` cannot be scoped to a parent, to roots, or to a subtree, so
  any hierarchy question means dragging the full list through the context
  window and filtering by hand.
- `get_ticket` shows a ticket's `parent_id` but neither its children nor its
  full ancestor chain, so single-ticket context is not self-contained.
- Cycle protection exists server-side but surfaces to MCP clients as an opaque
  `internal` error.

## Scope

This round is **MCP-layer only** — no new gRPC RPC and no proto change. The one
exception is a small error-mapping fix in `api/ticket_handler.go` (item #5).

Delivered:

1. `parent_id` in the `list_tickets` / `find_tickets` text lines.
2. Parent scoping on `list_tickets` (`parent_id`, `roots_only`, `descendants`).
3. `get_ticket` returns direct children and the full ancestor chain.
4. Clean client-facing error when a reparent would create a cycle.

**Explicitly deferred to a follow-up spec:** transactional batch reparent
(a `reparent_tickets` tool or an extension of `reorder_tickets`). Doing it
transactionally requires extending `api/ticket.proto`
(`ReorderTicketsRequest` / `TicketPriorityOrder` carry only priority+order,
not parent) plus regen, handler, and `internal/tickets` work — out of scope for
this MCP-only round.

## Key enabling fact

`list_tickets`, `find_tickets`, `get_ticket`, and `update_ticket` all already
call `sess.GetTickets(ctx)`, which returns the **entire** ticket set. Every
tree operation in this spec — parent index, direct-children lookup, transitive
descendants, ancestor walk — is therefore an in-memory computation over data
the handler already holds. No additional round trips.

## Design

### #1 — `parent_id` in the list/find text lines

`formatTicketList` (`internal/mcpserver/tickets.go`) currently renders one line
per ticket as `P<n>\t<id>\t<description>`. Append a `parent=<uuid>` token
**only when the ticket has a parent**; root tickets emit no extra token and pay
zero extra characters.

- **D1 (decided):** emit the **full parent UUID**, not a short id. The token
  must be joinable against the `id` column on other rows so the client can
  actually reconstruct the tree; an 8-char short id cannot join to a full-UUID
  `id`. With #2 in place, callers scope with a parent filter rather than
  dumping all rows, so the per-row cost is paid rarely.

New line shape (parent present):
`P<n>\t<id>\t<description>\tparent=<parent-uuid>`

Root line is unchanged: `P<n>\t<id>\t<description>`.

The structured output (`TicketListItem.ParentID`) is already correct and does
not change.

### #2 — parent scoping on `list_tickets`

Add three fields to `ListTicketsInput`:

| Field | Type | Meaning |
|-------|------|---------|
| `parent_id` | string (uuid) | Restrict results to children of this ticket. |
| `roots_only` | bool | Restrict to top-level tickets (null parent). |
| `descendants` | bool | With `parent_id`, return the whole transitive subtree instead of just direct children. Excludes the parent ticket itself. |

Resolution order inside the handler:

1. Validate (see D2). 
2. Select the candidate set by structure:
   - neither `parent_id` nor `roots_only` → all tickets (current behaviour);
   - `roots_only` → tickets with no parent;
   - `parent_id` without `descendants` → tickets whose parent is exactly `parent_id`;
   - `parent_id` with `descendants` → all transitive descendants of `parent_id`
     (BFS/DFS over a parent→children index), excluding `parent_id` itself.
3. Apply the existing visibility/priority filter
   (`include_completed`, `include_closed`, `priority`) to the selected set, so
   the scope of a bulk operation is explicit rather than silently open-only.

- **D2 (decided):** strict validation.
  - unknown `parent_id` (no such ticket) → `not_found` (catches typos rather
    than returning a misleading empty list);
  - `parent_id` and `roots_only` both set → `invalid_input`;
  - `descendants` set without `parent_id` → `invalid_input`.

`find_tickets` is a relevance-ranked full-text search and is **not** given these
structural filters in this round — its text line still gains the `parent=` token
from #1.

### #3 — deferred

See Scope. Not implemented this round.

### #4 — `get_ticket` self-contained context

The handler already fetches all tickets, so children and ancestors are free.

Add to `GetTicketOutput` (context alongside the ticket, not fields *of* the
ticket, so they live on the output rather than on `TicketDTO`):

```go
type TicketRef struct {
    ID          string `json:"id"`
    Description string `json:"description"`
    Status      string `json:"status,omitempty"` // "", "closed", or "done"
}

type GetTicketOutput struct {
    Ticket    TicketDTO   `json:"ticket"`
    Children  []TicketRef `json:"children"`  // direct children
    Ancestors []TicketRef `json:"ancestors"` // root -> ... -> parent
}
```

- **Children:** direct children only. **D3 (decided):** include **all** direct
  children regardless of status, each carrying a short status marker
  (`[closed]` / `[done]`, nothing for open). `get_ticket` is single-ticket
  context where completeness matters and a ticket has few direct children, so
  there is no row-count blowup.
- **Ancestors:** the full chain from the root down to the immediate parent,
  ordered root → … → parent, built by walking `parent_id` upward. Empty for a
  root ticket. This overlaps with the existing "local ticket files should
  include the parent chain" work item.

Both are rendered into the `formatTicketDetail` text block (the read path the
Claude.ai connector sees) as `children:` and `ancestors:` sections, in addition
to the structured output. `formatTicketDetail` gains the children/ancestor
slices as parameters (or a small dedicated formatter is introduced) since it
now needs data beyond a single `TicketDTO`.

### #5 — clean cycle error

Cycle protection already exists: `internal/tickets/ticket.go` runs
`checkNoCycle` on every parent change and returns `ErrCycleDetected`, so a
ticket cannot currently be made its own descendant via `update_ticket`. The
only gap is the surfaced error: `api/ticket_handler.go`'s `UpdateTicket` wraps
the failure with a plain `fmt.Errorf(... %w ...)` and no gRPC status code, so it
reaches the client as `codes.Unknown` → the default case in
`internal/mcpserver/errors.go` → `{Code: "internal", ...}`.

- **D4 (decided):** in `api/ticket_handler.go`, detect
  `errors.Is(err, tickets.ErrCycleDetected)` and return
  `status.Error(codes.InvalidArgument, err.Error())`. `GRPCStatusToMCPError`
  already maps `codes.InvalidArgument` → `invalid_input`, so the MCP client
  receives a clean `invalid_input: setting this parent would create a cycle`.
  This touches `api/` (just outside `internal/mcpserver`) but is small and
  self-contained. The rejected alternative — string-matching the message inside
  the MCP layer — is brittle and couples layers.

## Testing

Following the existing `tickets_test.go` and `update_ticket_parent_test.go`
patterns:

- **#1:** assert `formatTicketList` emits `parent=<uuid>` for a child and omits
  it for a root.
- **#2:** table-driven tests over an in-memory ticket forest for: `roots_only`,
  direct children, `descendants` subtree, interaction with
  `include_closed`/`include_completed`/`priority`, and the three validation
  errors (unknown parent → `not_found`; `parent_id`+`roots_only` →
  `invalid_input`; `descendants` without `parent_id` → `invalid_input`).
- **#4:** assert `get_ticket` output carries the right children (with status
  markers) and the root→parent ancestor chain, for a mid-tree ticket and a root
  ticket (empty ancestors); assert the text block renders both sections.
- **#5:** handler-layer test that a cycle-inducing update returns
  `codes.InvalidArgument`, and (if practical) an MCP-layer test that it surfaces
  as `invalid_input`.

Run with `just test` (race) and lint with `just lint` before completion.

## Out of scope

- Transactional batch reparent (#3).
- Structural filters on `find_tickets`.
- Any proto or new-RPC change.
