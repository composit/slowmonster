# Transactional batch reparent for the MCP tools

**Date:** 2026-08-27
**Branch:** `reparent-tickets`
**Status:** Approved design, ready for implementation planning

## Problem

Moving N tickets under a new parent through the MCP server currently means N
separate `update_ticket` calls — N round trips, and a partial failure leaves the
tree half-moved. This is the follow-up item deferred from the ticket-hierarchy
work (`2026-08-27-mcp-ticket-hierarchy-design.md`, item #3): a single
**transactional** batch reparent so a bulk move is atomic and cycle-safe.

Unlike that MCP-only round, this one **crosses the proto/server boundary**:
`update_ticket` reparents one ticket at a time, and `reorder_tickets` carries
only priority+order (not parent), so neither can do an atomic multi-ticket
reparent. A new RPC is required.

## Scope

Deliver an atomic, single-target batch reparent end to end:

- **Proto:** new `ReparentTickets` RPC + request/response messages.
- **`internal/tickets`:** a transactional `ReparentTickets` with ownership
  validation, cycle detection, batch update, and return of the moved rows.
- **`api/`:** thin handler mapping domain errors to gRPC status codes.
- **`slowmo/client`:** a `Session.ReparentTickets` wrapper.
- **MCP:** a `reparent_tickets(ids, parent_id)` tool returning the moved set.

**Batch shape:** single target — every ticket in `ids` moves under the same
`parent_id` (a UUID, or null to make them top-level roots). This matches the
originally-proposed `reparent_tickets(ids, parent_id)` and keeps the
transactional cycle check simple and provably correct.

**Out of scope (YAGNI):** per-item distinct parents; auto-reordering within the
new sibling set (the client can call `reorder_tickets` afterward); any change to
`update_ticket` or `reorder_tickets`.

## Key enabling facts

- **Transactional template already exists.** `internal/tickets/reorder.go`'s
  `ReorderTickets` is the pattern to mirror: `database.Pool.Begin` →
  `defer tx.Rollback` → `validateTicketOwnership(ctx, tx, userID, ids)` →
  batch `UPDATE ... FROM (SELECT unnest(...))` → `tx.Commit`. Atomic by
  construction; a failed check returns before commit, so nothing moves.
- **Cycle detection already exists.** `checkNoCycle` → `isAncestor` is a
  recursive CTE walking up the `parent_id` chain. `ErrCycleDetected` is the
  package sentinel, and `api/ticket_handler.go` already maps it to
  `codes.InvalidArgument` (via `mapUpdateTicketError`), which the MCP layer
  surfaces as `invalid_input`.
- **`update_ticket` reparents any owned ticket** (open or closed) — only
  `reorder_tickets` is open-only. Batch reparent matches `update_ticket`.

## Design

### Proto (`api/ticket.proto`)

Add one RPC to `TicketServ` and two messages. The response returns the moved
tickets so callers see the new linkage without a follow-up fetch.

```proto
service TicketServ {
  // ... existing RPCs ...
  rpc ReparentTickets(ReparentTicketsRequest) returns (ReparentTicketsResponse) {}
}

message ReparentTicketsRequest {
  repeated string ids = 1;         // tickets to move (non-empty)
  optional string parent_id = 2;   // new parent UUID; unset/empty => make roots
}

message ReparentTicketsResponse {
  repeated Ticket tickets = 1;      // the moved tickets, post-update
}
```

`parent_id` is `optional string`: **absent/empty means "clear parent" (make the
tickets roots)**; a set value is the new parent UUID. (There is no need to
distinguish absent from empty here — both mean roots — so a plain `optional
string` is sufficient; no `Nullable` wrapper.)

Regenerate with `just generate` after editing the proto.

### `internal/tickets/reparent.go`

New file, mirroring `reorder.go`. One exported function, one transaction:

```go
func ReparentTickets(ctx context.Context, userID uuid.UUID,
    ids []uuid.UUID, parentID *uuid.UUID) ([]Ticket, error)
```

Steps inside a single tx (`Begin` + `defer Rollback`):

1. **Guard:** empty `ids` → return `ErrNoTickets` (new sentinel;
   maps to `invalid_input`). 
2. **Validate ownership** of every id, and of `parentID` when non-nil, against
   `userID`. Reuse the ownership idea from `reorder.go` but **without** the
   `closed_at IS NULL` restriction — a new helper
   `validateTicketsOwned(ctx, tx, userID, ids)` that checks
   `user_id = @user AND id = ANY(@ids)` only. On mismatch return
   `ErrTicketNotOwned` (existing sentinel; maps to `not_found`). Validate the
   parent with the same helper (single-element slice) when non-nil.
3. **Cycle check** (skipped when `parentID` is nil): one recursive CTE walks up
   from `parentID` collecting it plus all its ancestors, and returns
   `ErrCycleDetected` if any of them is in `ids`:

   ```sql
   WITH RECURSIVE chain AS (
     SELECT id, parent_id FROM tickets WHERE id = @parent_id AND user_id = @user_id
     UNION ALL
     SELECT t.id, t.parent_id FROM tickets t JOIN chain c ON t.id = c.parent_id
   )
   SELECT EXISTS (SELECT 1 FROM chain WHERE id = ANY(@ids))
   ```

   Because every ticket moves under the *same fixed* target, the moves do not
   interact, so this single check against the current tree is complete: it
   catches self-parenting (`parentID ∈ ids`) and "target is a descendant of a
   moved ticket" (an ancestor of `parentID` is in `ids`). Run on `tx`.
4. **Batch update:**
   `UPDATE tickets SET parent_id = @parent, updated_at = @now WHERE id = ANY(@ids)`
   with `@parent` = the UUID or `NULL`. Bumping `updated_at` keeps `slowmo sync`
   conflict detection correct.
5. **Fetch** the moved rows (`SELECT ... WHERE id = ANY(@ids)`, scanned into
   `Ticket`) and `Commit`. Return the moved tickets.

New sentinel: `ErrNoTickets = errors.New("no ticket ids provided")`.
Reused sentinels: `ErrTicketNotOwned`, `ErrCycleDetected`.

### `api/ticket_handler.go`

Thin handler:

```go
func (s *Server) ReparentTickets(ctx, req) (*ReparentTicketsResponse, error)
```

- Extract `userID` from context.
- Parse `req.Ids` to `[]uuid.UUID` (reuse `parseUUIDs`); parse `parent_id` to a
  `*uuid.UUID` (nil when unset/empty).
- Call `tickets.ReparentTickets`; map the result back to `[]*Ticket` via the
  existing `ticketToA`.
- **Error mapping:** generalize the existing `mapUpdateTicketError` (rename to
  `mapTicketError`, or add a sibling) so `ErrCycleDetected → InvalidArgument`,
  `ErrTicketNotOwned → NotFound`, `ErrNoTickets → InvalidArgument`, others pass
  through. The MCP layer's `GRPCStatusToMCPError` then yields `invalid_input` /
  `not_found`.

### `slowmo/client/tickets.go`

```go
func (s *Session) ReparentTickets(ctx, ids []string, parentID *string) ([]*api.Ticket, error)
```

Builds the request (`parent_id` set only when non-nil), calls the gRPC client,
returns `resp.Tickets`.

### MCP tool (`internal/mcpserver/tickets.go`)

New `reparent_tickets` tool, registered alongside the others:

```go
type ReparentTicketsInput struct {
    IDs      []string         `json:"ids"        jsonschema:"ticket UUIDs to move (non-empty)"`
    ParentID Nullable[string] `json:"parent_id"  jsonschema:"new parent UUID; null to make them top-level roots"`
}
type ReparentTicketsOutput struct {
    Tickets []TicketListItem `json:"tickets"` // the moved tickets
}
```

- Requires `slowmo.write` scope.
- `parent_id` uses the existing `Nullable[string]` tri-state (mirrors
  `update_ticket`), with an input-schema override so an explicit JSON `null` is
  accepted — reuse the `updateTicketInputSchema` pattern. Absent or null →
  clear parent (roots); a value → that parent.
- Handler: scope check → session → `sess.ReparentTickets(ctx, in.IDs, parent)` →
  `GRPCStatusToMCPError` on error → project the moved tickets to
  `TicketListItem` and render via `formatTicketList` for the text block (the
  Claude.ai connector read path), returning `ReparentTicketsOutput`.
- Tool description states: moves the given tickets under one parent (or null =
  roots) atomically; a cycle or unknown id fails the whole batch.

## Error handling

| Condition | Domain error | gRPC code | MCP code |
|-----------|--------------|-----------|----------|
| empty `ids` | `ErrNoTickets` | `InvalidArgument` | `invalid_input` |
| id or parent not owned by user | `ErrTicketNotOwned` | `NotFound` | `not_found` |
| move would create a cycle | `ErrCycleDetected` | `InvalidArgument` | `invalid_input` |
| any DB failure | wrapped | `Unknown`→default | `internal` |

All failures occur before `Commit`, so the tree is never left half-moved.

## Testing

- **`internal/tickets` (integration, `//go:build integrationTest`, live PG** —
  as the rest of the package):
  - happy path: N tickets under X → all have `parent_id = X`, `updated_at`
    bumped, returned set matches;
  - roots: N tickets with `parent_id = nil` → all `parent_id` NULL;
  - cycle rejection: moving a ticket under its own descendant returns
    `ErrCycleDetected` and **nothing changed** (rollback verified);
  - self-parent: `parentID ∈ ids` → `ErrCycleDetected`;
  - ownership: an id (or the parent) owned by another user → `ErrTicketNotOwned`,
    nothing changed;
  - empty ids → `ErrNoTickets`.
- **`api/` handler (white-box `package api`):** error-mapping unit test
  (`ErrCycleDetected → InvalidArgument`, `ErrTicketNotOwned → NotFound`,
  `ErrNoTickets → InvalidArgument`, passthrough); UUID/parent parsing.
- **MCP (`package mcpserver_test`):** schema generation includes the new tool
  (extend `TestRegisterTicketTools_SchemaGen`); a `parent_id` null/value/absent
  tri-state schema test (mirror `update_ticket_parent_test.go`); tool-wiring
  test with a fake session asserting the moved set is projected to list items.

Run `just test` (race), `just test-integration` (needs `just dev` Postgres),
and `just lint` (0 issues) before completion. Regenerate `*.pb.go` with
`just generate` after the proto change.

## Decisions (approved)

- **D1:** reparent any *owned* ticket, open or closed (matches `update_ticket`,
  not reorder's open-only rule).
- **D2:** return the moved tickets; the MCP tool surfaces them as
  `TicketListItem` lines.
- **Single-target batch** (`ids` all → one `parent_id`), enabling the
  single-query cycle check.
- **New `reparent_tickets` tool + `ReparentTickets` RPC** (not an extension of
  `reorder_tickets`).
