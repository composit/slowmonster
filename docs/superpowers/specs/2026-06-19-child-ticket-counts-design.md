# Child Ticket Counts — Design

**Date:** 2026-06-19
**Branch:** `child-ticket-counts`

## Goal

In the web UI, each listed ticket should display a badge showing the number of
direct children it has, so a user can see at a glance which tickets have
sub-tickets without drilling in.

## Scope & decisions

- **Which children count:** direct children only (one level), matching what the
  ticket lists actually display. The lists use `filterOpen`
  (`web/handlers.go`), which excludes only **closed** tickets (`closed_at IS
  NULL`) and still shows completed ones. To keep the badge consistent with what
  a user sees when they drill in, the count uses the same rule: `closed_at IS
  NULL`. Completed-but-not-closed children are counted.
- **Where:** both lists. The root tickets page and the "Child Tickets" section
  of the ticket detail page both render through the shared `ticket_list_item`
  template, so a single change covers both.
- **Zero case:** hide the badge entirely when the count is 0.
- **Display:** a simple badge showing the number, with a tooltip
  (`title` attribute) reading "N open children".

## Architecture

Single grouped query computes counts for every displayed ticket at once (no
N+1). The counts travel on `pageData` and the template looks each one up by
ticket ID.

### Data layer — `internal/tickets/ticket.go`

New function:

```go
func CountOpenChildren(ctx context.Context, userID uuid.UUID, parentIDs []uuid.UUID) (map[uuid.UUID]int, error)
```

- Returns a map from parent ticket ID → number of open (non-closed) direct
  children. Parents with zero open children are simply absent from the map.
- Empty `parentIDs` → return an empty map without querying.
- Query (named args per repo convention):

  ```sql
  SELECT parent_id, COUNT(*) AS n
  FROM tickets
  WHERE user_id = @user_id
    AND parent_id = ANY(@parent_ids)
    AND closed_at IS NULL
  GROUP BY parent_id
  ```

- Iterate rows, scanning `parent_id` (uuid) and `n` (int64 → int), building the
  map. Standard error wrapping with `fmt.Errorf("...: %w", err)`.

### Web layer — `web/handlers.go`

- Add two fields to `pageData`:
  - `ChildCounts map[uuid.UUID]int` — used by the list templates for per-row
    lookups.
  - `ChildCount int` — used when re-rendering a single `ticket_list_item`
    fragment (the `toggleComplete` path).
- `rootTickets`: after `filterOpen` + `SortForDisplay`, collect the displayed
  ticket IDs, call `CountOpenChildren`, set `ChildCounts` on the page data.
- `ticketDetail`: same for `openChildren`.
- `toggleComplete`: when it re-renders the `ticket_list_item` fragment (list
  checkbox path), also compute that single ticket's open-child count and set
  `ChildCount`, so the badge survives a checkbox toggle. (The
  `ticket_completed_control` path is unaffected.)

### Template — `web/templates/ticket_list.html`

- `ticket_list` passes the count into each item:

  ```
  {{template "ticket_list_item" (dict "Ticket" . "ChildCount" (index $.ChildCounts .ID))}}
  ```

  `index` on a nil/absent map key yields 0, so this is safe when `ChildCounts`
  is nil.
- `ticket_list_item` renders the badge only when the count is positive:

  ```
  {{if gt .ChildCount 0}}<span class="badge children" title="{{.ChildCount}} open children">{{.ChildCount}}</span>{{end}}
  ```

  `.ChildCount` resolves correctly in both render contexts: as a map key when
  invoked via `ticket_list` (dict), and as a `pageData` field when invoked
  directly via `toggleComplete`.

## Why this design

- One grouped query avoids an N+1 across the list.
- Counts live on `pageData` rather than on the `tickets.Ticket` domain struct,
  keeping the domain type clean and not disturbing the `pgx.RowToStructByName`
  scans used everywhere else.
- Adding both `ChildCounts` (map) and `ChildCount` (scalar) lets the shared
  item template stay valid whether it receives a dict (list path) or a
  `pageData` (single-fragment path).

## Testing

- **Template unit tests** (no DB, via `newTestHandlers` + `h.render`, mirroring
  the existing completed-control tests in
  `web/ticket_completed_internal_test.go`):
  - Rendering `ticket_list` with `Tickets` + `ChildCounts` shows the number
    badge and the tooltip for tickets with count > 0.
  - The badge is absent for tickets with count 0 / missing from the map.
- **Integration test** (`//go:build integrationTest`, live Postgres) for
  `CountOpenChildren`: seed parents with a mix of open and closed children,
  assert the returned map. Requires `just dev` before `just test-integration`.

## Out of scope

- Recursive / total descendant counts (only direct children).
- Counting on any surface other than the two ticket lists (e.g. breadcrumbs,
  reports).
