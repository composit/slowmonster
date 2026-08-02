# Child Ticket Priorities in ticket.slowmo.yaml — Design

Date: 2026-08-02
Branch: `child-ticket-priorities`

## Goal

`child_tickets` entries in `ticket.slowmo.yaml` currently show only the child's
path and description. Show each child's priority in the entry so the parent
file reads as a prioritized overview without opening each child file.

## Format

Priority sits between the path and the description, as `p<N>`:

```yaml
child_tickets:
  - ./1a2b3c4d/ticket.slowmo.yaml - p1 - clean up resume. Add AI stuff
  - ./5e6f7a8b/ticket.slowmo.yaml - p3 - file taxes
  - ./9c0d1e2f/ticket.slowmo.yaml - p99 - someday - learn sailing
```

- A child with no priority (nil) keeps today's format:
  `./<shortID>/ticket.slowmo.yaml - <description>` — no empty `p -` segment.
- The child's `parent:` line is unchanged (children only, per design decision).

## Scope

Only `formatChildPaths` in `slowmo/sync/marshal.go` changes behavior. The
priority is display-only, regenerated on every pull like the description.

## Push safety (why no parser changes are needed)

- `ChildPathFromEntry` cuts at the **first** `" - "`, so the extracted path is
  unaffected by the new segment.
- `buildChildEntries` (`push.go`) discards everything after the path for
  path-format entries and substitutes the server-side description; the `p<N>`
  text is never pushed anywhere.
- Plain-text entries (new-child creation) are untouched — they don't match the
  path format.
- Editing the `p<N>` text by hand has no effect, same as editing the
  description suffix today. Priorities are still changed via the child's own
  `priority:` field or `priorities.md`.

## Implementation

- **`slowmo/sync/marshal.go`** — `formatChildPaths` gains the priority
  segment: when `c.Priority != nil`, format the entry as
  `"%s - p%d - %s"`; otherwise keep `"%s - %s"`.
- **`CLAUDE.md`** — update the documented `child_tickets` format string.

## Error handling

No new failure modes: formatting only, no parsing, no network or DB changes.

## Testing

Unit tests in `slowmo/sync` (external test package, `t.Parallel()`, per lint
gates):

- Child with priority renders `- p<N> -` between path and description.
- Child with nil priority renders the legacy two-segment format.
- Round-trip: a marshaled ticket whose children carry priorities still parses
  (`ParseFileTicket`) and `ChildPathFromEntry`/`ShortIDFromChildPath` still
  extract the correct path/short ID from the new entry format.
- Closed children remain omitted (existing behavior, guarded by tests).
