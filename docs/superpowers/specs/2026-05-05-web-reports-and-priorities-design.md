# Web UI: Reports section and priority pages

## Goal

Surface two existing slowmonster concepts in the web UI that today are only reachable from the CLI:

1. **Reports** — the named report definitions stored in the DB and rendered as Markdown by `slowmo sync`. The web UI gets an index page and one detail page per report, executed fresh on every visit.
2. **Priority pages** — one page per effective-priority level (P1, P2, P3, …) showing every open ticket at that level across the whole user's ticket tree, plus an index page listing the levels the user actually has tickets at.

Both new sections link back to individual ticket detail pages so users can drill in.

## Scope

### In scope
- Read-only HTML pages behind `requireAuth`.
- Adding `Reports` and `Priorities` links to the top nav.
- A small refactor that splits new web handlers out of `web/handlers.go` into per-domain files.
- Sharing the report-cell formatters between the Markdown renderer and the new HTML templates.
- Tests for new handlers, templates, and helpers.

### Out of scope (YAGNI)
- Creating, editing, or deleting report definitions from the web UI — the CLI remains the only authoring surface.
- Caching or memoization of report executions; reports run fresh on every visit.
- Running-timer controls on priority pages beyond the existing global running banner.
- Drag-reorder on priority pages — `order` is per-parent, so reordering across parents has no defined semantics.

## User-facing behavior

### Routes

All behind `requireAuth`:

- `GET /reports` — index of every report defined for the user.
- `GET /reports/{name}` — one report's executed result.
- `GET /priority` — index of priority levels at which the user has at least one open ticket.
- `GET /priority/{n}` — flat list of every open ticket whose effective priority is `n`.

### Top nav

Insert two links between `Tickets` and `Logout`:

```
slowmonster | Tickets · Reports · Priorities · Logout
```

### Reports index

- Lists report names for the user, alphabetically (matches `reports.List` ordering).
- Each row: name (link to `/reports/{name}`) and a muted entry count.
- Empty state: "No reports defined."

### Report detail

- Header: `{{.Report.Name}}`, sub-line `Generated {{formatDateTime .Executed.GeneratedAt}}` (in the user's timezone).
- Table with columns: `Ticket | Metric | Style | Weeks | Value | Goal | % | Δ` — same columns and ordering (sorted by percent ascending) as the Markdown renderer in `slowmo/reports/markdown.go`.
- Ticket cell is a link to `/tickets/{full-uuid}` with the ticket description as anchor text.
- 404 if the name does not validate or no row matches for the user.

### Priorities index

- Determined dynamically: walks the user's open tickets, computes effective priority, and lists each level for which `Count > 0`.
- Each row: `P{Level}` linking to `/priority/{Level}` with a muted count.
- Sorted ascending by level.
- Empty state: "No prioritized tickets."

### Priority page

- Header: `Priority {{.PriorityLevel}}`.
- Each row shows:
  - A breadcrumb of ancestor descriptions (root → immediate parent), each linking to that ancestor's ticket page, separated by `›`. Omitted for tickets with no parent.
  - The ticket itself rendered like the homepage list item (description, optional P-badge, optional due-badge), linking to `/tickets/{ID}` with HTMX swap into `main` and `hx-push-url="true"`.
- Ticket scope: open (`closed_at == nil`), regardless of `completed_at` (matches homepage behavior — completed-but-not-closed rows are visible with their checkbox checked).
- 404 if `n` is not a positive integer.

### Effective-priority semantics

Reused from the existing `ticketEffectivePriority` in `internal/tickets/sort.go`:

- **P1** = explicit `priority == 1` OR `due_date` within the next 7 days.
- **P2** = explicit `priority == 2` OR `start_time <= now`.
- **PN (N ≥ 3)** = explicit `priority == N`.
- Anything else: no priority, omitted from priority pages.

### Sort order within a priority page

Within a single priority bucket, where `order` is per-parent and not comparable across the tree:

1. `due_date` ascending (nil last)
2. `start_time` ascending (nil last)
3. `id` ascending (stable tiebreaker)

## Implementation plan

### `internal/reports`

Two additive helpers; no breaking changes to existing callers:

- `report.go` — `GetByName(ctx context.Context, userID uuid.UUID, name string) (*Report, error)`. Single SELECT against `reports`, then `entriesForReport` to load entries. Returns `ErrNotFound` if no row matches.
- `run.go` — `RunOne(ctx context.Context, userID uuid.UUID, def *Report) (Executed, error)`. Public wrapper that calls `time.Now().UTC()` and the existing private `runOne`. `RunAll` continues to work unchanged.

### `internal/reports/format.go` (new file)

Extract the cell formatters currently embedded in `slowmo/reports/markdown.go` so the HTML template and the Markdown renderer share one source of truth. Public surface:

- `FormatValue(metric, style string, value float64) string`
- `FormatGoal(metric string, goal float64) string`
- `Percent(value, goal float64) float64`
- `FormatPercent(value, goal float64) string`
- `FormatDelta(metric, style string, value, goal float64) string`

`slowmo/reports/markdown.go` is updated to call these, removing the duplicated `valueCell`, `goalCell`, `percentCell`, `percent`, `deltaCell`, and `formatHoursMinutes` helpers.

### `internal/tickets`

- `sort.go` — rename unexported `ticketEffectivePriority` to public `EffectivePriority`. Signature unchanged: `(t *Ticket, now, oneWeek time.Time) (priority int64, hasPriority bool)`. Existing internal caller in `SortForDisplay` updated.
- `ticket.go` — `GetAncestorsForMany(ctx context.Context, userID uuid.UUID, ticketIDs []uuid.UUID) (map[uuid.UUID][]Ticket, error)`. One recursive CTE that descends from each leaf to its root, scoped to `user_id`, returning a map keyed by leaf ticket ID with each value sorted root-first → immediate-parent-last (matching `GetAncestors`). Tickets with no parent get an empty slice. Empty input returns an empty map.

### `web/`

Split new handlers into per-domain files alongside `handlers.go`:

- `handlers_reports.go` (new) — `reportsIndex`, `reportDetail`.
- `handlers_priorities.go` (new) — `prioritiesIndex`, `priorityPage`.

Existing `handlers.go` keeps the `handlers` struct and shared helpers (`pageData`, `render`, `serverError`, etc.). The new files use the same struct receivers.

#### `pageData` extensions in `handlers.go`

Add fields used only by the new templates. Zero values are harmless on existing renders:

```go
Reports        []reports.Report
Report         *reports.Report
Executed       *reports.Executed
PriorityLevels []PriorityCount  // {Level int64; Count int}
PriorityLevel  int64
PriorityRows   []PriorityRow    // {Ticket tickets.Ticket; Ancestors []tickets.Ticket}
```

`PriorityCount` and `PriorityRow` are declared in `handlers_priorities.go`.

#### Routes

Registered in `server.go` after the existing protected routes:

```go
mux.Handle("GET /reports",          h.requireAuth(http.HandlerFunc(h.reportsIndex)))
mux.Handle("GET /reports/{name}",   h.requireAuth(http.HandlerFunc(h.reportDetail)))
mux.Handle("GET /priority",         h.requireAuth(http.HandlerFunc(h.prioritiesIndex)))
mux.Handle("GET /priority/{n}",     h.requireAuth(http.HandlerFunc(h.priorityPage)))
```

#### Handler logic

- `reportsIndex`: `reports.List(ctx, userID)` → render `reports_list_page.html`.
- `reportDetail`: parse name → `reports.GetByName` (404 on `ErrNotFound`) → `reports.RunOne` → render `report_detail.html`.
- `prioritiesIndex`: `tickets.GetTicketsByUserID` → filter `closed_at == nil` → bucket by `EffectivePriority` (skip `hasPriority == false`) → render `priorities_list_page.html` sorted ascending.
- `priorityPage`: parse `n` (positive int64; 404 otherwise) → `GetTicketsByUserID` → filter open + effective priority == n → collect IDs → `GetAncestorsForMany` → sort by due, start, id → render `priority_page.html`.

#### Template funcs

The new formatters in `internal/reports/format.go` are wired into `templateFuncs()` (`web/funcs.go`) so the report detail template can call `formatValue`, `formatGoal`, `formatPercent`, `formatDelta` directly.

### Templates

Four new files under `web/templates/`:

- `reports_list_page.html` — full page; uses `nav`, `running_banner`, `footer` like `ticket_list_page.html`.
- `report_detail.html` — full page; renders the table.
- `priorities_list_page.html` — full page; renders the index.
- `priority_page.html` — full page; renders the breadcrumb + ticket-list-item rows.

`templates/layout.html` updated to add `Reports` and `Priorities` links to the `nav` block.

### Tests

`web/handlers_test.go` (table-driven, matching existing style):

- **Reports index** — empty state; populated state asserts name + entry count + link target.
- **Report detail** — 404 for unknown name; happy path with one seeded entry asserts table row, ticket-link target, and generated-at sub-line.
- **Priorities index** — only levels with open tickets appear; counts match; closed tickets ignored; explicit-priority and implicit-priority tickets both contribute.
- **Priority page**:
  - explicit priority match,
  - implicit P1 promotion (due within 7 days),
  - implicit P2 promotion (start_time <= now),
  - closed tickets excluded,
  - completed-but-not-closed tickets included,
  - cross-tree: nested P1 ticket appears,
  - parent breadcrumb rendered with links to each ancestor,
  - 404 for `n=0`, negative, non-numeric.

`internal/reports/run_test.go` — direct `RunOne` happy path (delegated logic already covered by existing `RunAll` tests; verify `RunOne` returns the same `Executed` shape for one definition).

`internal/reports/report_test.go` — `GetByName` happy path + `ErrNotFound` + ownership scoping.

`internal/reports/format_test.go` — direct tests on the extracted formatters (replicate the existing slowmo/reports markdown_test.go cases that exercise the cell helpers).

`internal/tickets/sort_test.go` — keep existing `SortForDisplay` tests intact; add a direct `EffectivePriority` test covering each branch.

`internal/tickets/ancestors_test.go` (new file or merge into existing tests for `GetAncestors`) — `GetAncestorsForMany` with: shared ancestors deduped in fetch, root tickets returning empty slices, ownership scoping, empty input.

`slowmo/reports/markdown_test.go` — existing assertions remain valid against the refactored renderer that delegates to `internal/reports/format.go`. No new behavior, but rerun.

## Risks and trade-offs

- **Renaming `ticketEffectivePriority` → `EffectivePriority`** is a breaking rename inside `internal/tickets`. Only one caller (`SortForDisplay`) exists; the rename is mechanical. Listed here to flag it as a deliberate API surface widening.
- **`GetAncestorsForMany` is a new query**: a single recursive CTE keyed off `unnest(@ids::uuid[])` keeps it to one round trip. If misimplemented this could slip into N+1; tests assert one call covers many leaves.
- **Report execution cost on every page view**: each `/reports/{name}` runs every entry's `GetTotals`. For a report with N entries, that's N queries. Acceptable given expected scale (handful of entries per report); revisit if it shows up in profiling.
- **Effective priority on priorities index**: requires loading all of the user's tickets in memory to bucket them. Same cost as the existing homepage sort. Acceptable at current scale.
- **Cross-tree priority pages may surface tickets with confusing context** if descriptions are short — the parent-path breadcrumb mitigates this.
