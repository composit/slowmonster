# Editable Child Priorities in `child_tickets` — Design

Date: 2026-08-02
Branch: `editable-child-priorities`

## Goal

The `p<N>` segment in `child_tickets` entries is currently display-only.
Make it live in both directions on `slowmo sync push --file <parent yaml>`:

- A **plain-text entry** (new child) may carry a `p<N> - ` prefix that sets
  the new child's priority at creation.
- Editing the `p<N>` segment of a **path-format entry** (existing child)
  updates that child's priority; deleting the segment clears it.

This supersedes the display-only decision in
`2026-08-02-child-ticket-priorities-design.md`.

## Format

```yaml
child_tickets:
  - ./1a2b3c4d/ticket.slowmo.yaml - p1 - clean up resume   # existing: p1 is live
  - p2 - write the quarterly report                        # new child, priority 2
  - buy milk                                               # new child, no priority
```

Grammar (unchanged from the display format, now parsed):

- Path entry: `./<shortID>/ticket.slowmo.yaml[ - p<digits>] - <description>`
- Plain entry: `[p<digits> - ]<description>`

Absence of the segment on a path entry means **nil priority**: pushing a
path entry without `p<N>` clears the child's priority. This is symmetric
with marshaling, which omits the segment for nil-priority children — the
file is a mirror; what you push is what you meant.

## Behavior

### New children (plain-text entries)

In `pushChildChanges` (`slowmo/sync/push.go`), where `newDescs[i]` currently
becomes the description verbatim, a helper parses an optional `p<digits> - `
prefix; the remainder becomes the description and the number is set as
`Priority` on the `CreateTicket` call. `BuildOrderedItems` is unchanged —
the prefix is stripped at creation time. (New-child ordering matches nothing
server-side, so the prefix riding through the ordering step is harmless.)

### Existing children (path-format entries)

A helper parses the optional `p<digits>` segment between path and
description. `buildChildEntries` (`push.go`) collects the desired priority
per child full ID (a `map[string]*int64`; nil value = clear).

`ApplyOrderUpdates` (`slowmo/tickets/child_order.go`) gains the desired
priorities and sends **one** `UpdateTicket` per child when order or priority
changed (comparing desired against the server child's current `Priority`).
No RPC when neither changed.

### Per-child staleness guard (priority only)

Priorities are also writable from the child's own file, `priorities.md`, and
the MCP server, and a child's priority change does not bump the parent's
`updated_at` — so the parent-level `ErrTicketConflict` check cannot catch a
stale parent file. Guard per child: if the child's server `updated_at`
differs from the value recorded in `.state.json` at last pull, **skip that
child's priority change with a `slog` warning** (order updates still apply,
matching today's behavior). The child's priority is applied on the next
pull-then-push cycle.

### Bug fix in the shared update path: `cloneTicketWithOrder`

`cloneTicketWithOrder` omits `CompletedAt`, `RecurrenceCount`, and
`RecurrenceUnit`, while server-side `mergeTicket`
(`internal/tickets/ticket.go`) overwrites all merged fields unconditionally —
so today's child-order updates silently wipe those three fields on
completed/recurring children. Priority updates ride the same clone →
`UpdateTicket` path, so fix the clone here: copy `CompletedAt`,
`RecurrenceCount`, and `RecurrenceUnit` from the source ticket.

## Edge cases

- A description literally beginning with `p2 - ` is indistinguishable from
  the priority syntax and is parsed as one (accepted; escape hatch: create
  the child, then fix the description in the child's own file). The same
  ambiguity already exists in the display format.
- `p0` and large values are passed through as-is; the server owns validation.
- The child's own `priority:` field and `priorities.md` remain independent
  write paths; last push wins, subject to their own conflict checks.
- Closed children are still omitted from `child_tickets`, so their
  priorities are unreachable from the parent file (unchanged).
- Deleting a child's entire **line** leaves that child untouched (today's
  behavior: unlisted children get no order updates, and now no priority
  updates either). Only a present line with the segment removed clears.

## Scope of changes

- `slowmo/sync/push.go` — parse priority from plain entries at creation;
  collect desired priorities from path entries; staleness guard.
- `slowmo/sync/paths.go` (or `marshal.go`) — parse helpers for the two entry
  forms.
- `slowmo/tickets/child_order.go` — `ApplyOrderUpdates` takes desired
  priorities, single combined `UpdateTicket`; `cloneTicketWithOrder` carries
  `CompletedAt`/`RecurrenceCount`/`RecurrenceUnit`.
- `CLAUDE.md` — document that the `p<N>` segment is editable and that
  omission clears priority.

No proto, server, web, or MCP changes.

## Error handling

- Unknown child short IDs: unchanged (warn + skip).
- Stale child (moved server-side since pull): warn + skip priority change
  only.
- `UpdateTicket`/`CreateTicket` failures: unchanged — error propagates and
  lands in the parent file's `sync_errors`.

## Testing

Unit tests (external test packages, `t.Parallel()`, per lint gates):

- Parse helpers: plain entry with/without `p<N> - ` prefix; path entry with
  `p<N>`, without, and with a description containing ` - p3 - ` mid-text
  (only the segment directly after the path counts).
- Push (fake client): new child created with priority; new child without
  prefix gets nil priority; editing `p<N>` on a path entry updates the
  child's priority; deleting the segment clears it; unchanged priority and
  order sends no `UpdateTicket`; order+priority change sends exactly one.
- Staleness guard: child with drifted `updated_at` keeps its server
  priority; order update still applies; warning logged.
- Clone fix: order/priority update preserves `CompletedAt`,
  `RecurrenceCount`, `RecurrenceUnit` on the outgoing ticket.
- Round-trip: marshaled prioritized entries parse back to the same
  priorities (pull → push is a no-op).
