# Fix partial-update clobbering in CLI and sync clients

**Date:** 2026-08-02
**Status:** Approved

## Problem

The gRPC `UpdateTicket` endpoint has full-replace semantics: the server's
`mergeTicket` copies Description, Notes, Priority, Order, ParentID, ClosedAt,
CompletedAt, StartTime, RecurrenceCount, and RecurrenceUnit unconditionally
from the incoming message. Three clients hand-build partial `api.Ticket`
messages, so every field they omit is silently cleared server-side:

1. `slowmo/tickets/notes.go` (`EditNotes`) omits `Order`, `CompletedAt`,
   `RecurrenceCount`, `RecurrenceUnit` — editing notes clears a ticket's
   order, completion state, and recurrence.
2. `slowmo/tickets/child_order.go` (`cloneTicketWithOrder`) omits
   `CompletedAt`, `RecurrenceCount`, `RecurrenceUnit` — reordering children
   clears them.
3. `slowmo/sync/push.go` (`doPush`) builds its update via `FileTicketToAPI`;
   `Order` is not a YAML field, so every file push clears the ticket's order.

The MCP server is not affected — it already fetches the ticket and mutates
only the requested fields.

## Fix (approach: send the full ticket, mutated)

No server or proto changes. Clients send the complete current ticket with
only the intended change applied, eliminating hand-maintained field lists so
a future proto field cannot reintroduce the bug.

- **`notes.go`**: `EditNotes` already holds the full fetched `*api.Ticket`.
  Delete the literal; set `ticket.Notes = newNotes` on the fetched message
  and pass it to `UpdateTicket`. Server-owned fields it now carries
  (anchors, created/updated timestamps) are ignored by `mergeTicket`.
- **`child_order.go`**: `cloneTicketWithOrder(src, order)` returns
  `proto.Clone(src).(*api.Ticket)` with `Order` set to the given value.
  Signature and callers unchanged; the doc comment ("all fields copied")
  becomes accurate.
- **`push.go`**: `doPush` keeps building the update from the YAML file — the
  file is the source of truth for every user-editable field, and
  empty-string-clears semantics must keep working. After conversion, copy
  `Order` from the current server ticket (already available from
  `checkServerState`'s `allTickets` result, matched by full ID) onto the
  update. If the server ticket is somehow absent from the list, leave
  `Order` nil (matches current behavior; `checkServerState` errors earlier
  in practice).

## Testing

The affected packages already use fake clients that capture `UpdateTicket`
arguments. New tests, written first (TDD):

- `notes_test`: `EditNotes` on a ticket with `Order`, `CompletedAt`,
  `RecurrenceCount`/`RecurrenceUnit` set sends an update preserving all of
  them (and the new notes).
- `child_order_test`: `cloneTicketWithOrder` preserves `CompletedAt` and
  recurrence fields while overriding `Order`.
- `push_test`: a push for a ticket whose server copy has `Order` set sends
  that `Order`; a push still clears a field deliberately emptied in the YAML
  (guard that clear semantics survive).

Gates: `just test`, `just lint`.

## Out of scope

Server-side partial updates / field masks; MCP server (already safe);
`CreateTicket` literals (new tickets have nothing to preserve).
