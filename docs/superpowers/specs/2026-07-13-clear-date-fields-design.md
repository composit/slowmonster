# Clear Date Fields in Ticket Edit Form — Design

## Problem

The ticket edit form (`web/templates/ticket_form.html`) renders Start Time and
Due Date as `<input type="datetime-local">`. The backend already clears a date
when the field is submitted empty (`parseFormDateTime("")` returns nil in
`web/handlers.go`, and `mergeTicket` in `internal/tickets/ticket.go` assigns
the value unconditionally). But there is no UI affordance for emptying a
`datetime-local` input — native clearing is fiddly on desktop and often
impossible in mobile pickers — so users cannot reliably clear a date once set.

## Design

Add a "Clear" button next to each of the two date inputs in the ticket form.
Pressing it empties the input client-side; submitting the form then clears the
date on the server via the existing empty-value path. No backend changes.

- Each date input is wrapped in a `<div class="date-row">` flex container
  holding the input and a `<button type="button" class="button secondary
  small">Clear</button>`.
- The button uses an inline `onclick` that sets the input's value to the empty
  string — consistent with existing inline handlers in `layout.html` and
  `account_menu.html` (no CSP restricts this).
- New `.date-row` CSS rule in `web/static/style.css`: flex row with a small
  gap; the input flexes to fill remaining width.
- The buttons also render on the New Ticket form, where they are harmless
  (clearing an already-empty input is a no-op).

## Alternatives considered

- **Per-field "clear" checkbox** — more markup and server-side handling for no
  benefit; the empty-value path already exists.
- **Rely on native input clearing** — status quo; unusable on mobile.

## Testing

Template render test (Go, `web` package internal test, following the
`newTestHandlers` + `h.render` pattern in `csrf_render_internal_test.go`)
asserting the rendered edit form contains a clear handler for both
`start_time` and `due_date`. Backend clearing behavior is already covered by
`TestParseFormDateTime`.
