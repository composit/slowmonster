# Unprioritized Tickets Page

**Date:** 2026-07-29
**Status:** Approved

## Problem

The web UI lists open tickets by effective priority (`/priority` index,
`/priority/{n}` per-level pages), but tickets with no effective priority are
invisible: `bucketByPriority` drops them from the index and no page lists
them. Users need a page showing all unprioritized open tickets.

## Definition of "unprioritized"

The domain layer already defines it: `tickets.EffectivePriority`
(`internal/tickets/sort.go`) returns `has == false` for open tickets with no
explicit priority, no due date within the 7-day lookahead, and no start time
at or before now. The new page shows exactly these tickets — the complement
of the existing `/priority/{n}` pages, so every open ticket appears on
exactly one priority-family page.

## Design

### Route and handler

- `GET /priority/unprioritized`, registered in `web/server.go` alongside the
  other priority routes and wrapped in `h.requireAuth`. The literal segment
  takes precedence over the `GET /priority/{n}` wildcard under Go's ServeMux
  precedence rules, so `priorityPage` is untouched.
- New handler `unprioritizedPage` in `web/handlers_priorities.go`, mirroring
  `priorityPage`:
  1. Load tickets via `tickets.GetTicketsByUserID`.
  2. `filterOpen`, then keep tickets where `EffectivePriority` returns
     `has == false` (new helper `unprioritizedTickets`, the complement of
     `matchingPriorityTickets`).
  3. Fetch breadcrumbs with `tickets.GetAncestorsForMany`, build rows with
     the existing `buildPriorityRows`, sort with `sortPriorityRows`.
  4. Render `unprioritized_page.html`, or the `unprioritized_swap` define
     when the request is HTMX (same pattern as `priorityPage`).
- Reuses the existing `PriorityRows` field on `pageData`; no `PriorityLevel`
  is set. `ActiveNav` stays `"priorities"`.

### Template

New `web/templates/unprioritized_page.html` mirroring `priority_page.html`:

- `unprioritized_partial.html` — page header titled "Unprioritized" and the
  same row markup as `priority_partial.html` (ancestor breadcrumb path,
  ticket link, due-date badge). No priority badge branch is needed —
  unprioritized tickets can't have one — but keeping identical row markup is
  fine since the `{{if .Ticket.Priority}}` guard renders nothing.
- `unprioritized_page.html` — full page wrapper (head/nav/running
  banner/footer).
- `unprioritized_swap` — HTMX swap define with `oob_title`.
- Empty state: "No unprioritized tickets."

### Priorities index entry

- `prioritiesIndex` additionally counts open tickets where
  `EffectivePriority` returns `has == false` and passes it as a new
  `UnprioritizedCount int` field on `pageData`.
- `priorities_list_page.html` renders an "Unprioritized (N)" entry after the
  priority-level list, linking to `/priority/unprioritized` with the same
  `hx-get`/`hx-target="main"`/`hx-push-url` attributes as the level links.
  Rendered only when the count is > 0.
- The "No prioritized tickets." empty state renders only when there are
  neither leveled nor unprioritized tickets; the entry joins the same
  `priorities-list` ul as the level links to avoid doubled list borders.

## Alternatives considered

- **Top-level `/unprioritized` route** — breaks URL grouping with the other
  priority pages for no benefit. Rejected.
- **`/priority/0` as a magic level** — `priorityPage` deliberately 404s on
  `n <= 0`; overloading it obscures intent. Rejected.
- **Only tickets with a nil explicit `priority` field** — would double-list
  tickets (e.g. one due tomorrow with no explicit priority appears on both
  P1 and unprioritized). Effective priority is the definition the rest of
  the UI uses. Rejected.

## Testing

Internal tests in `web/`, following `handlers_priorities_internal_test.go`
and `handlers_priorities_partial_internal_test.go` patterns:

- `unprioritizedTickets` filtering: excludes explicit-priority tickets,
  due-within-a-week tickets, and started tickets; includes tickets with no
  signals, far-future due dates, and future start times.
- Full-page render: rows sorted per `sortPriorityRows`, breadcrumbs present,
  empty state.
- HTMX request renders the swap define with OOB title.
- Priorities index: shows "Unprioritized (N)" with correct count; hides the
  entry when every open ticket has an effective priority.
