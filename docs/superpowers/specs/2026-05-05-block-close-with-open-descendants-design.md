# Block Closing a Ticket With Un-Closed Descendants

## Goal

Reject any ticket update that closes a ticket while one or more of its
descendants (at any depth) is still open. A "closed" ticket is one whose
`closed_at` column is non-NULL.

## Motivation

Tickets form a tree via `parent_id`. Today nothing prevents a user from
closing a parent while children remain open, which leaves the descendants
in a state that is inconsistent with the parent's lifecycle.

## Scope

In scope:

- Reject the close action in `internal/tickets.UpdateTicket` when the
  ticket has any un-closed descendant at any depth.

Out of scope:

- API/web surface mapping. The new error bubbles up like the existing
  `ErrCycleDetected` does today (generic 500 in the web layer). UX for
  rejected edits is a known pre-existing gap that should be addressed in
  a separate change.
- Cascade-closing children. If the user wants to close a parent, they
  must close descendants first.
- Auto-reopening descendants when a parent reopens. Un-closing is
  unaffected by this rule.
- Create-time checks. A newly created ticket has no descendants, so the
  rule cannot fire on insert.

## Design

### New sentinel error

`internal/tickets/ticket.go`, alongside `ErrCycleDetected`:

```go
// ErrUnclosedDescendants is returned when an update would close a
// ticket that still has un-closed descendants.
var ErrUnclosedDescendants = errors.New("ticket has un-closed descendants")
```

### Descendant probe

`internal/tickets/ticket.go`, alongside `isAncestor`. A single recursive
CTE walks `parent_id` downward starting from the ticket being closed,
scoped to the user, and returns `EXISTS` for any row whose `closed_at`
is NULL. The starting ticket itself is excluded from the walk (we only
care about its descendants):

```go
func hasUnclosedDescendant(ctx context.Context, userID, ticketID uuid.UUID) (bool, error) {
    var exists bool

    err := database.Pool.QueryRow(ctx,
        `WITH RECURSIVE descendants AS (
            SELECT id, closed_at FROM tickets
            WHERE parent_id = @ticket_id AND user_id = @user_id
            UNION ALL
            SELECT t.id, t.closed_at FROM tickets t
            JOIN descendants d ON t.parent_id = d.id
            WHERE t.user_id = @user_id
        )
        SELECT EXISTS (SELECT 1 FROM descendants WHERE closed_at IS NULL)`,
        pgx.NamedArgs{
            "ticket_id": ticketID,
            "user_id":   userID,
        },
    ).Scan(&exists)
    if err != nil {
        return false, fmt.Errorf("checking descendants: %w", err)
    }

    return exists, nil
}
```

Notes:

- The user scope appears in both the seed and recursive arms. Tickets
  are user-scoped in this codebase, and a malformed cross-user
  `parent_id` should never participate in the walk.
- `EXISTS` short-circuits, so the query stops as soon as one open
  descendant is seen.

### Hook in `UpdateTicket`

Trigger only on the **open → closed transition**:

```go
if originalOld.ClosedAt == nil && newTicket.ClosedAt != nil {
    has, err := hasUnclosedDescendant(ctx, userID, newTicket.ID)
    if err != nil {
        return &Ticket{}, fmt.Errorf("checking descendants on close: %w", err)
    }
    if has {
        return &Ticket{}, ErrUnclosedDescendants
    }
}
```

Placement: after `applyAnchorLifecycle` and the recurrence trigger,
before `validateTicket`. This keeps the in-memory invariants validated
together and isolates the one DB-touching check, mirroring how the
cycle check sits before validation today.

Behavior matrix:

| Old `ClosedAt` | New `ClosedAt` | Check fires? |
|---|---|---|
| `nil`          | non-nil        | yes          |
| non-nil        | non-nil        | no (already closed; field re-save) |
| non-nil        | `nil`          | no (un-close is always allowed)    |
| `nil`          | `nil`          | no                                 |

### Race window

Same TOCTOU gap as the existing cycle check: a concurrent update could
un-close a descendant between the probe and the `UPDATE`. This matches
the project's current consistency posture and is not addressed here. If
this becomes a real-world problem, a `BEFORE UPDATE` trigger or a
single-statement guarded UPDATE would close the gap.

## Files Touched

- `internal/tickets/ticket.go`
  - Add `ErrUnclosedDescendants`.
  - Add `hasUnclosedDescendant`.
  - Add the transition check in `UpdateTicket`.

No other files change.

## Testing

The existing `tickets` package tests are pure-unit
(`validate_test.go`, `recurrence_test.go`); the parallel cycle check
(`isAncestor`) has no test today. We follow the same pattern: lean on
`go build`, `golangci-lint`, and `nilaway` to keep the change honest,
and verify behavior end-to-end via the dev environment if needed.

If we later add `-tags integrationTest` infrastructure for this
package, the natural cases to cover are:

- Open descendant blocks close.
- All-closed descendants allow close.
- No descendants allow close.
- Un-closing a parent with open descendants is allowed.
- Updating non-`closed_at` fields on an already-closed ticket with open
  descendants is allowed (rule must not fire on every save).
