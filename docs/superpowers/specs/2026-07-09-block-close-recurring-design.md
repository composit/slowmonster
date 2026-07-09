# Block Closing a Recurring Ticket

## Goal

Reject any ticket update that closes a ticket while it still carries
recurrence fields. When rejected, return a message that instructs the
user to remove the recurrence fields before closing. A "closed" ticket
is one whose `closed_at` column is non-NULL; a "recurring" ticket is one
whose `recurrence_count` (and `recurrence_unit`) are set.

## Motivation

A recurring ticket is designed to bounce forward: completing it advances
`start_time`/`due_date` to the next occurrence rather than finishing it
(`applyRecurrence`). Closing such a ticket is therefore contradictory —
the recurrence would keep it conceptually "live" while `closed_at`
marks it done. Rather than silently reconcile the two, we refuse the
close and tell the user to first drop the recurrence fields (turning it
into an ordinary one-shot ticket), after which closing behaves normally.

## Scope

In scope:

- Reject the close action in `internal/tickets.UpdateTicket` when the
  ticket being closed is recurring. This is the single source of truth,
  so every client (web, `slowmo sync`/vim, MCP, CLI, gRPC) inherits the
  behavior.
- Surface a user-visible message in the **web UI** close control.

Out of scope:

- The auto-advance-on-**complete** behavior (`applyRecurrence`) is
  unchanged. This change only concerns `closed_at`, not `completed_at`.
- Create-time checks. Creating a ticket that is simultaneously closed
  and recurring via `InsertTicket` is not guarded (per decision); the
  request is specifically about closing an existing ticket.
- Cascade or auto-mutation of the recurrence fields. We do not strip the
  recurrence fields for the user; we refuse and let them do it.
- Re-opening (un-closing) a ticket, which is always allowed.

## Design

### New sentinel error

`internal/tickets/ticket.go`, alongside `ErrUnclosedDescendants` and
`ErrCycleDetected`:

```go
// ErrCannotCloseRecurring is returned when an update would close a
// ticket that still has its recurrence fields set. The user must clear
// recurrence_count / recurrence_unit before the ticket can be closed.
var ErrCannotCloseRecurring = errors.New(
	"cannot close a recurring ticket; remove the recurrence fields (recurrence_count, recurrence_unit) before closing",
)
```

The error string is the user-facing message. It propagates verbatim
through the gRPC `UpdateTicket` handler (which wraps with
`fmt.Errorf("updating ticket: %w", err)`) and is what `slowmo sync
push` records into a file's `sync_errors` field.

### Guard function

`internal/tickets/ticket.go`, a pure sibling of `checkClosable` that
needs no DB access:

```go
// checkNotRecurringOnClose returns ErrCannotCloseRecurring if the update
// closes a ticket that still carries recurrence fields. It is a no-op
// unless the update transitions the ticket from open to closed.
func checkNotRecurringOnClose(old, updated *Ticket) error {
	if old.ClosedAt != nil || updated.ClosedAt == nil {
		return nil
	}

	if updated.RecurrenceCount != nil {
		return ErrCannotCloseRecurring
	}

	return nil
}
```

`RecurrenceCount` alone is the recurrence marker, mirroring how
`applyRecurrence` and `applyAnchorLifecycle` gate on
`RecurrenceCount != nil` (count and unit are always set together by
`validateTicket`).

### Hook in `UpdateTicket`

Placed immediately before the existing `checkClosable` call
(`ticket.go:345`), so the cheaper in-memory recurrence check runs before
the DB-touching descendants probe:

```go
if recErr := checkNotRecurringOnClose(&originalOld, newTicket); recErr != nil {
	return &Ticket{}, recErr
}

if closeErr := checkClosable(ctx, userID, &originalOld, newTicket); closeErr != nil {
	return &Ticket{}, closeErr
}
```

`originalOld` is the pre-merge DB snapshot already captured at
`ticket.go:330`; `newTicket` is the merged result. This sits after
`applyAnchorLifecycle` and the recurrence-on-complete trigger, before
`validateTicket`, matching the placement of the sibling checks.

Behavior matrix:

| Old `ClosedAt` | New `ClosedAt` | Recurring? | Fires? |
|---|---|---|---|
| `nil`     | non-nil | yes | **yes** |
| `nil`     | non-nil | no  | no  |
| non-nil   | non-nil | yes | no (already closed; field re-save) |
| non-nil   | `nil`   | yes | no (un-close always allowed) |
| `nil`     | `nil`   | yes | no  |

### Web UI surfacing

Two paths in `web/handlers.go` set `closed_at`:

1. **`toggleClosed`** (the detail-page "Closed" checkbox,
   `POST /tickets/{id}/close`). On
   `errors.Is(err, tickets.ErrCannotCloseRecurring)`, re-render the
   `ticket_closed_control` fragment at **HTTP 200** with
   `pageData.Error` set to `err.Error()`. Because `UpdateTicket`
   returned an error, `closed_at` was never persisted, so the re-rendered
   checkbox is unchecked and the message appears beside it.

   A bare `http.Error(..., 400)` is deliberately **not** used here:
   htmx does not swap the DOM on a non-2xx response, so the message
   would never reach the user. Returning the fragment at 200 both
   reverts the optimistic checkbox and shows the reason.

2. **`updateTicket`** (the full ticket form, which sets `closed_at` when
   `closed=true`, `handlers.go:447`). On the same `errors.Is` match,
   return `http.Error(w, err.Error(), http.StatusBadRequest)`, mirroring
   the existing form-validation error handling a few lines above
   (`handlers.go:437`). This is a full form round-trip, not an inline
   htmx swap, so a 400 with the message is consistent with the other
   validation failures on that path.

Template change in `web/templates/ticket_detail_partial.html`, inside
the `ticket_closed_control` define block:

```html
{{if .Error}}<span class="error">{{.Error}}</span>{{end}}
```

`pageData.Error` and the `.error` CSS class already exist; no new
plumbing is required.

### Vim / `slowmo sync` — no code change

The vim workflow closes a ticket by setting `closed_at: NOW` in the
`ticket.slowmo.yaml` and pushing. If the recurrence fields are still
present, `sync push` gets `ErrCannotCloseRecurring` back from the gRPC
`UpdateTicket` and writes the message into the file's `sync_errors`
field (existing behavior for push failures). The user removes the
`recurrence_count` / `recurrence_unit` lines and pushes again. No
change to the sync package.

### MCP / CLI — no code change

Both surface the `UpdateTicket` error directly, which now carries the
message.

## Files Touched

- `internal/tickets/ticket.go`
  - Add `ErrCannotCloseRecurring`.
  - Add `checkNotRecurringOnClose`.
  - Call it in `UpdateTicket` before `checkClosable`.
- `web/handlers.go`
  - Handle the sentinel in `toggleClosed` (render fragment at 200 with
    `Error` set).
  - Handle the sentinel in `updateTicket` (400 with message).
- `web/templates/ticket_detail_partial.html`
  - Render `.Error` inside `ticket_closed_control`.

No other files change. No migration, no `.proto` change.

## Testing

Unlike the descendants check (`hasUnclosedDescendant`, which needs a
DB), `checkNotRecurringOnClose` is a pure in-memory function and is
unit-testable without Postgres.

- **Core unit tests** (`internal/tickets`, following
  `validate_test.go`'s table style) driving `checkNotRecurringOnClose`
  directly:
  - open → closed, recurring ⇒ `ErrCannotCloseRecurring`
  - open → closed, non-recurring ⇒ nil
  - already-closed recurring, field re-save ⇒ nil
  - un-close (closed → open) recurring ⇒ nil
  - no close transition (open → open) recurring ⇒ nil
- **Web template test** (`web`, mirroring
  `TestTicketCompletedControl_RendersUnchecked` in
  `web/ticket_completed_internal_test.go`). Those tests render fragments
  directly via `h.render(w, r, "ticket_closed_control", pageData{...})`
  with no DB, so the natural assertion is: rendering
  `ticket_closed_control` with `pageData.Error` set produces the message
  text and an unchecked checkbox; rendering with `Error` empty produces
  no error span. This covers the template change. The `toggleClosed`
  handler wiring itself (`errors.Is` → set `Error` → render) is thin and
  calls `UpdateTicket`/`GetTicketByID` against `database.Pool`, so it is
  verified via the core sentinel test plus manual/dev-env exercise
  rather than a DB-backed unit test.
- Run `just test` (race) and `just lint` (golangci-lint + nilaway).
