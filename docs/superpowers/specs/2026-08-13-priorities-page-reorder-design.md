# Reorder tickets on the priority page (web UI)

## Goal

Let a user drag-reorder the tickets shown on a single priority-level page
(`/priorities/{n}`) in the web UI, persisting the new order with the same
semantics as the `priorities.md` reorder flow (`slowmo reorder` /
`tickets.SetTicketOrders`): position sets a relative `order`, priority is
preserved.

## Scope

**In scope:** drag-to-reorder on the numbered per-level priority page
(`/priorities/{n}`).

**Out of scope:**

- Reordering on the unprioritized or unstarted pages.
- Cross-level or cross-section moves (dragging a ticket to a different
  priority, or in/out of unprioritized/unstarted). Reordering stays within one
  level and never changes a ticket's priority.
- Any new endpoint, client script, or domain logic.

## Background: what already exists

The reorder machinery is already built and used on other ticket lists (ticket
children, search results); the priority page simply doesn't use it.

- **Client:** `web/static/drag.js` initializes SortableJS on every
  `<ul class="ticket-list">`, using `.drag-handle` as the drag handle and each
  `<li data-id="...">` for identity. On drop it POSTs
  `{ "ids": [...] }` (the new order) to `/tickets/reorder` with the
  `X-CSRF-Token` header read from `<meta name="csrf-token">`.
- **Loaded everywhere:** the shared `head` template (`web/templates/layout.html`)
  already includes SortableJS, `drag.js`, and the CSRF meta tag. The priority
  page renders `{{template "head" .}}`, so all of it is already present on
  `/priorities/{n}`.
- **Server:** `POST /tickets/reorder` → `handlers.reorderTickets`
  (`web/handlers.go`) parses the IDs and calls
  `tickets.SetTicketOrders(ctx, userID, ids)`, which assigns sequential
  1-based `order` values in list position, preserving each ticket's priority,
  after validating ownership + open status. Returns `204`.

So this feature is: adopt the drag markup on the priority list, and make the
priority-page handler honor `order` when sorting so the saved order is
reflected on reload.

## Changes

### 1. Honor `order` in the priority-page sort

`web/handlers_priorities.go` currently sorts every priority-group page with
`sortPriorityRows`, which orders by `start_time` asc (nil last) then `id`,
**deliberately ignoring `order`**. That comment was correct for *raw* order
(which is per-parent), but `SetTicketOrders` / `ReorderTickets` assign a **flat
sequence across the whole level**, so after a reorder the values are comparable
within that level.

Add a new sort used **only** by `priorityPage`:

```
sortPriorityRowsByOrder(rows):
    order asc, nil last;            // reordered tickets first, in saved order
    then start_time asc, nil last;  // fallback for never-reordered tickets
    then id asc                     // stable tiebreak
```

`priorityPage` calls `sortPriorityRowsByOrder(rows)` instead of
`sortPriorityRows(rows)`. `sortPriorityRows` is left unchanged so the
unprioritized/unstarted `groupPage` behavior is untouched.

The `order` value is already loaded: `GetTicketsByUserID` selects all
`ticketColumns`, and `tickets.Ticket.Order` is a `*float64` (nil when unset),
so no query change is needed. The nil-last comparison operates on that
`*float64` — reuse the existing `compareNilLast` pattern (it currently handles
`*time.Time`; add or inline an equivalent for the float pointer).

### 2. Make the priority list draggable

In `web/templates/priority_page.html`, `priority_partial.html`:

- Change `<ul class="priority-list">` to `<ul class="priority-list ticket-list">`
  so `drag.js` auto-initializes it.
- On each `<li>`: add `data-id="{{.Ticket.ID}}"` and a drag handle
  `<span class="drag-handle" aria-hidden="true">⠿</span>` as the first child,
  matching `ticket_list_item`.

The existing breadcrumb/ancestor markup and the ticket link stay as-is. No
change to `unprioritized_page.html`.

### 3. CSS

Confirm `.priority-list` and `.ticket-list` coexist without visual conflict in
`web/static/style.css` (the `<li>`s now carry a `.drag-handle`). Add or adjust
rules only as needed so the handle aligns with the existing priority-row
layout; avoid restyling unrelated lists.

## Data flow

1. `GET /priorities/{n}` → `priorityPage` loads open tickets, filters to level
   `n`, builds rows, sorts with `sortPriorityRowsByOrder`, renders
   `priority_partial.html` (now with `data-id` + handles).
2. `drag.js` (already loaded) initializes SortableJS on the `.ticket-list`.
3. User drags a row; on drop the browser POSTs the new ID order to
   `/tickets/reorder`.
4. `reorderTickets` → `SetTicketOrders` assigns sequential `order`, preserving
   priority; returns `204`. SortableJS has already moved the DOM node, so no
   swap is needed.
5. On next load of `/priorities/{n}`, `sortPriorityRowsByOrder` reflects the
   saved order.

## Error handling

- Invalid/foreign/closed ticket IDs: already handled by
  `reorderTickets` (400) and `SetTicketOrders` ownership validation
  (`ErrTicketNotOwned`).
- A failed POST leaves the DB unchanged; the DOM shows the optimistic order
  until reload, matching the existing behavior of other draggable lists. No new
  handling added (consistent with the rest of the app).

## Testing

- **Render test** (`web/*_render_internal_test.go` style): the priority page
  renders each row with `data-id`, a `.drag-handle`, and the `ticket-list`
  class on the `<ul>`.
- **Sort unit test**: `sortPriorityRowsByOrder` covers order-asc, nil-order
  last, start_time fallback for equal/nil order, and id tiebreak.
- Existing coverage for `/tickets/reorder` and `SetTicketOrders` already
  exercises the persistence path; no new handler tests needed.

## Files touched

- `web/handlers_priorities.go` — add `sortPriorityRowsByOrder`; use it in
  `priorityPage`.
- `web/templates/priority_page.html` — draggable markup.
- `web/static/style.css` — handle alignment if needed.
- Tests: priority-page render test + sort unit test.
