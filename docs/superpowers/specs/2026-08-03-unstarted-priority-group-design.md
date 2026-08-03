# Unstarted Priority Group — Design

Date: 2026-08-03
Status: approved

## Problem

Today a ticket whose `start_time` has passed is silently promoted into the
priority-2 display group (`EffectivePriority` in `internal/tickets/sort.go`,
mirrored by `apiEffectivePriority` in `slowmo/tickets/sort.go` and
`assignGroup2` in `slowmo/tickets/reorder.go`). Recurrence completion
additionally clears `priority` and `order` so the ticket resurfaces only via
that promotion. This couples scheduling to prioritization and makes the
stored priority fields unreliable.

## New semantics

- A ticket with `start_time > now` displays in a new **Unstarted** group,
  regardless of its stored `priority`.
- A ticket with `start_time <= now` or no `start_time` displays under its
  explicit priority, or **Unprioritized** if it has none. The
  "past start_time ⇒ priority 2" promotion is removed entirely.
- Grouping is pure display classification. It never reads or writes the
  stored `priority` / `order` fields beyond classifying; nothing about a
  ticket changes when its `start_time` passes — only where it is displayed.
- Group order everywhere: `Priority 1..N`, `Unprioritized`, `Unstarted`.
- Within Unstarted, tickets sort by `start_time` ascending (soonest first),
  then ID. Other groups keep their existing order/ID sorting.

## Approach

A single group classifier per layer replaces the effective-priority
functions. It returns a group value — `Unstarted` | `Numbered(level)` |
`Unprioritized` — with an intrinsic rank (numbered < unprioritized <
unstarted) so sorting, CLI grouping, and web bucketing all consume the same
classification and cannot drift.

Rejected alternative: keep the `(int64, bool)` signatures and add a separate
`IsUnstarted` predicate. Smaller diff, but every caller must remember to
check the predicate first — the same scattered-convention problem this
change removes.

## Changes by surface

### Core: `internal/tickets`

- `sort.go`: new classifier (e.g. `Group(t, now)`) replaces
  `EffectivePriority` / `isPriorityTwo`. `SortForDisplay` sorts by group
  rank, then level, then order/ID (start_time then ID within Unstarted).
- `recurrence.go`: `applyRecurrence` still advances `start_time` from the
  anchor and clears `completed_at`, but **no longer clears `priority` or
  `order`**. A completed recurring ticket moves to Unstarted, then reappears
  at its retained priority when the next occurrence arrives. Anchor
  lifecycle (`applyAnchorLifecycle`) and validation are unchanged.

### CLI: `slowmo/tickets`

- `sort.go`: `apiEffectivePriority` replaced by the same classifier shape
  for `*api.Ticket`.
- `reorder.go`: `groupTickets` / `assignGroup2` collapse into the
  classifier. `formatGroupedTickets` renders a `# Unstarted` section after
  `# Unprioritized`. `ParseReorderPage` recognizes the heading:
  - Moving a line from `# Unstarted` into `# Priority N` sets priority and
    order as usual; the ticket keeps displaying under Unstarted until its
    start_time passes, then appears in Priority N.
  - Lines left under `# Unstarted` or `# Unprioritized` produce no priority
    assignment (existing unprioritized behavior extended to unstarted).

### Web: `web/`

- `handlers_priorities.go`: `bucketByPriority`, `matchingPriorityTickets`,
  `unprioritizedTickets` use the classifier; unstarted tickets are excluded
  from numbered and unprioritized pages. New handler for unstarted tickets
  sorted by start_time ascending.
- `server.go`: new route `GET /priority/unstarted` mirroring
  `/priority/unprioritized`.
- Templates: unstarted page mirroring the unprioritized page; the
  priorities index shows an "Unstarted" link after "Unprioritized" when the
  count is > 0.

### Unchanged surfaces

- **Sync** (`slowmo/sync`): `priorities.md` picks up the new section
  automatically via `BuildReorderPage` / `ParseReorderPage`.
- **MCP** (`internal/mcpserver`): exposes raw fields only; no grouping.
- **TUI** (`slowmo/tui`): sorts by `order` only; no grouping.
- **Reports**: no priority/start_time grouping.
- **Schema / proto / DB**: no changes. `start_time` and `start_time_anchor`
  keep their meaning; recurrence still requires `start_time`.

## Migration / back-compat

None. Open tickets that relied on the old promotion (past `start_time`,
NULL `priority` — typically recurring tickets whose priority was cleared on
their last completion) will display as Unprioritized after deployment. The
user re-prioritizes those by hand; from then on recurrence retains priority
so the situation does not recur.

## Testing

- Classifier: future/past/nil `start_time` × with/without explicit
  priority; boundary `start_time == now` counts as started.
- `SortForDisplay` (both layers): unstarted sorts last, after unprioritized;
  start_time-ascending within Unstarted.
- Reorder page: round-trip with an `# Unstarted` section; moving a line out
  of Unstarted assigns priority; lines left in place assign nothing.
- Recurrence: completion advances `start_time` and clears `completed_at`
  while preserving `priority` and `order` (rewrites the assertions in
  `recurrence_test.go` that expect clearing).
- Web: unstarted page renders and excludes started tickets; unprioritized
  page excludes unstarted tickets; priorities index shows the link only
  when unstarted tickets exist.
- Existing tests encoding the old promotion
  (`internal/tickets/sort_test.go`, `slowmo/tickets/sort_test.go`,
  `web/handlers_priorities_internal_test.go`) are rewritten to the new
  semantics.
