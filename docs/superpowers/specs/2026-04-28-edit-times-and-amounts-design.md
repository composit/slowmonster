# Edit Ticket Times and Amounts — Design

## Overview

The "edit ticket" web screen (`/tickets/{id}/edit`) gains two new sections —
**Times** and **Amounts** — that let the user create, edit, and delete the
time and amount records associated with that ticket. Each row is independently
editable via HTMX, mirroring the existing patterns used by `timer_controls`
and `ticket_closed_control`. The ticket's own Save button continues to
persist only ticket-level fields.

## Motivation

Today the user can only create times via the start/stop timer on the ticket
detail page, and there is no UI at all for amounts beyond what the JSON API
exposes. Manual corrections (a forgotten stop, a fat-fingered start, a wrong
amount) require API calls. This change brings full CRUD into the web UI on
the screen the user already visits to modify a ticket.

## Scope

In scope:

- Create, edit, delete time records on a ticket from the edit screen.
- Create, edit, delete amount records on a ticket from the edit screen.
- Auth and ownership enforcement on every new endpoint.

Out of scope:

- Showing times/amounts on the ticket detail page.
- A bespoke "stop running timer" button on the edit screen — the user can
  achieve the same by editing the running row's `ended_at`.
- Bulk operations.
- Editing the descriptions of times/amounts (these are not real columns;
  `Time.Description` and `Amount.Description` are joined from
  `tickets.description`).

## UI layout

The edit ticket form keeps all existing fields. Below the recurrence row and
above the form-actions buttons, two new sections appear:

```
[existing ticket fields...]
[Recurrence row]

──── Times ───────────────────────────────
[Add Time] button
┌─ row ───────────────────────────────────┐
│ Start: [datetime-local]                  │
│ End:   [datetime-local] (blank=running) │
│ [Save]  [Delete]                         │
└──────────────────────────────────────────┘
[…more rows, sorted by started_at desc]

──── Amounts ─────────────────────────────
[Add Amount] button
┌─ row ───────────────────────────────────┐
│ Amount: [number, step=any]              │
│ When:   [datetime-local]                 │
│ [Save]  [Delete]                         │
└──────────────────────────────────────────┘
[…more rows, sorted by amounted_at desc]

[Save ticket]  [Cancel]   ← unchanged, only saves ticket-level fields
```

Each row is always-editable (no display→edit toggle). Empty state for either
section: just the Add button plus a small "No times logged" / "No amounts
logged" hint.

## Routes

All new routes are protected by the existing auth middleware.

| Method | Path | Purpose | Response |
|---|---|---|---|
| `POST` | `/tickets/{id}/times` | Create a new time on this ticket. | New row HTML, swapped into the times list with `hx-swap="afterbegin"`. |
| `POST` | `/times/{id}` | Update `started_at` and/or `ended_at`. | Updated row HTML, swapped via `hx-swap="outerHTML"` on the row. |
| `DELETE` | `/times/{id}` | Delete the time. | 204 No Content. HTMX swaps the row to empty via `hx-swap="outerHTML"`. |
| `POST` | `/tickets/{id}/amounts` | Create a new amount on this ticket. | New row HTML. |
| `POST` | `/amounts/{id}` | Update `amount` and/or `amounted_at`. | Updated row HTML. |
| `DELETE` | `/amounts/{id}` | Delete the amount. | 204 No Content. |

## Defaults on create

- New time row: `started_at = now`, `ended_at = nil` (running). Server inserts
  immediately so the returned row has a real ID; the user can then adjust and
  Save.
- New amount row: `amount = 0`, `amounted_at = now`. Same insert-then-edit
  flow.

## Validation

**Time row (on save):**

- `started_at` is required; cannot be cleared.
- If `ended_at` is set, it must be strictly later than `started_at`. Violation
  returns 400 with an inline error swapped into the row.
- `ended_at` blank means a running timer; setting it on a previously-running
  row stops the timer (consistent with the existing `stopTimer` handler).

**Amount row (on save):**

- `amount` parses as a `float64`. Negative and zero are allowed (the data
  model has no such constraint today).
- `amounted_at` is required.

## Authorization

Each new handler:

1. Parses the path `{id}`.
2. For the create-on-ticket routes, calls `tickets.GetTicketByID(ctx, userID,
   ticketID)` to verify the ticket belongs to the authenticated user before
   inserting.
3. For update/delete routes, relies on the existing `Update*`/`Delete*`
   functions in `internal/tickets`, which already filter by `userID`.

## Data loading

`editTicketForm` is extended to load the ticket's times and amounts:

```go
times, err := tickets.GetTimesByUserID(r.Context(), userID, &tickets.TimeQuery{
    TicketIDs: []uuid.UUID{ticketID},
})
amounts, err := tickets.GetAmountsByUserID(r.Context(), userID, &tickets.AmountQuery{
    TicketIDs: []uuid.UUID{ticketID},
})
```

Both rely on existing query methods. Sort order: `started_at desc` for times,
`amounted_at desc` for amounts. (Sorting is applied in Go after the fetch to
avoid touching the SQL layer for this UI-only ordering.)

`pageData` gains two fields:

```go
Times   []tickets.Time
Amounts []tickets.Amount
```

## Time zones

`parseFormDateTime` already uses `time.Local` for the existing `start_time`
and `due_date` fields on the same form. The new datetime-local inputs follow
the same convention. No per-user timezone is introduced.

## File changes

| File | Change |
|---|---|
| `web/templates/ticket_form.html` | Add Times and Amounts sections below recurrence row. Each section iterates `.Times` / `.Amounts` and includes the row partial. |
| `web/templates/time_row.html` *(new)* | One editable time row partial: `started_at` and `ended_at` inputs, Save button (`hx-post="/times/{id}"`), Delete button (`hx-delete="/times/{id}"`). |
| `web/templates/amount_row.html` *(new)* | One editable amount row partial: `amount` and `amounted_at` inputs, Save and Delete buttons targeting `/amounts/{id}`. |
| `web/handlers.go` | Add 6 handlers (create/update/delete × time/amount). Extend `editTicketForm` to load times+amounts. Extend `pageData` with `Times`, `Amounts`. Add helper `parseFormFloat` for amount parsing. |
| `web/server.go` | Register 6 new routes. |

## Testing

- The `internal/tickets` CRUD functions are already covered by their package
  tests (`validate_test.go`, `recurrence_test.go`). No changes there since
  this work reuses them as-is.
- The web package has no existing handler tests to follow; this design does
  not introduce a new test framework. Verification is manual:
  - Add a time on the edit screen, set start and end, Save.
  - Edit an existing time's start; verify Save persists and the row updates.
  - Delete a time; verify the row disappears and the record is gone.
  - Repeat for amounts.
  - Verify a currently-running timer appears in the times list with empty
    `ended_at`, and that setting `ended_at` via the edit screen stops it
    (the running timer disappears from the detail page's `timer_controls`).
  - Verify `ended_at <= started_at` produces an inline error and does not
    persist.

## Risks and mitigations

- **Form gets long.** Many times/amounts could push the ticket-level Save
  button far down the page. Acceptable for v1; if it becomes a problem we
  can add a fixed action bar later.
- **Concurrent edits.** Two browser tabs editing the same row will silently
  overwrite each other (last write wins). The existing ticket update code
  has the same characteristic; not in scope to fix here.
- **No delete confirmation.** Mirrors the existing close-toggle UX. Add
  `hx-confirm` later if user feedback indicates accidental deletes.
