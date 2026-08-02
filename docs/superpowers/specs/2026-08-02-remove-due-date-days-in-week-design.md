# Remove `days_in_week` and `due_date` from tickets

**Date:** 2026-08-02
**Status:** Approved

## Goal

Delete the `days_in_week` and `due_date` ticket fields end to end — database,
proto, domain logic, gRPC handler, web UI, MCP server, CLI/TUI, and sync YAML —
along with all behavior that keys off due dates. `due_date_anchor` is part of
the due-date recurrence machinery and is removed with it.

## Behavior changes

1. **Recurrence anchors on `start_time` only.** The rule "a recurring ticket
   requires start_time or due_date" becomes "a recurring ticket requires
   start_time". `ErrRecurrenceNeedsAnchor`'s message changes accordingly. The
   anchor lifecycle (`applyAnchorLifecycle`) and completion-time shifting
   (`applyRecurrence`) drop their due-date halves.
2. **Sorting loses the due-soon rule.** Today a ticket due within 7 days is
   promoted to priority group 1 (`internal/tickets/sort.go` and the CLI's
   `slowmo/tickets/sort.go`). After removal, group 1 is explicit priority 1
   only. Group 2 (explicit 2, or `start_time <= now`) is unchanged.
3. **Validation shrinks.** `ErrDueBeforeStart` / `ErrDueDateBeforeStart` (sync)
   and `ErrDaysInWeekRange` (sync) are deleted, as is the due-date half of the
   anchor invariant.

## Migration (30)

`30_remove_days_in_week_due_date.up.sql`:

1. **Backfill:** for recurring tickets whose only anchor is a due date
   (`recurrence_count IS NOT NULL AND start_time IS NULL AND due_date IS NOT
   NULL`), copy `due_date` into `start_time` and `due_date_anchor` into
   `start_time_anchor`, so their recurrence cadence is preserved under the
   start-time-only rule.
2. **Drop columns:** `days_in_week`, `due_date`, `due_date_anchor`.

The down migration re-adds the three columns (all nullable, no defaults —
matching migrations 2/8/15) but cannot restore data. No constraints or
indexes reference these columns, so none need recreating.

## Proto

In `api/ticket.proto`, remove `days_in_week = 4`, `due_date = 8`,
`due_date_anchor = 17` and add `reserved 4, 8, 17;` (plus reserved names) so
old CLI clients never misread the wire format. Regenerate with `just
generate`.

## Code removal by layer

- **`internal/tickets/`** — `Ticket` struct fields (`DaysInWeek`, `DueDate`,
  `DueDateAnchor`), every SQL column list / named arg / scan, the update-merge
  assignments, recurrence anchor logic, sort rule, validation, and their
  tests.
- **`api/ticket_handler.go`** — proto↔domain conversion lines; tests.
- **`web/`** — form parsing in `handlers.go` (`due_date`, `days_in_week`),
  the "Due" badge in `priority_page.html`, `ticket_detail_partial.html`,
  `ticket_list.html`, `unprioritized_page.html`; the days/week badge; the Due
  Date and Days per Week inputs in `ticket_form.html`; priorities-handler and
  form tests.
- **`internal/mcpserver/tickets.go`** — `days_in_week` / `due_date` fields on
  the tool input/output structs and their tool schema descriptions.
- **`slowmo/sync/marshal.go`** — `FileTicket.DueDate` / `.DaysInWeek`,
  parse/format/validate paths, sentinel errors; tests. YAML decoding is
  non-strict (`yaml.Unmarshal`), so existing on-disk files containing the old
  keys still push cleanly, and the next `sync pull` rewrites them without the
  keys.
- **`slowmo/tickets/`** — CLI sort's due-soon rule and any display of the
  fields in reorder/notes output; tests.
- **`dev/seed.sql`** — drop the columns/values from seeded tickets.
- **Untouched:** historical docs under `docs/superpowers/plans/` and
  `specs/` keep their references; migrations 8/11/15 are immutable history.

## Testing

- Update existing unit tests that construct tickets with the removed fields.
- Recurrence tests: completion shifts `start_time` only; validation rejects
  recurrence without `start_time`.
- Sort tests: due-soon promotion cases become plain unprioritized/ordered
  cases.
- Migration backfill is plain SQL; verified by `just dev` + migrate against
  the dev database.
- Gate: `just test`, `just lint` (and `just test-integration` when a dev
  Postgres is up).
