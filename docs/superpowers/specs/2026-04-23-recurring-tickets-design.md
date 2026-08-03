# Recurring Tickets — Design

> **Superseded (2026-08-03):** completion no longer clears `priority`/`order`, and past-start tickets are no longer promoted to priority 2 — see [2026-08-03-unstarted-priority-group-design.md](2026-08-03-unstarted-priority-group-design.md).

## Overview

A ticket may optionally carry a recurrence interval (count + unit). When a
recurring ticket is marked complete, the server shifts its `start_time` and/or
`due_date` forward to the next future occurrence, clears `completed_at`,
`priority`, and `order`, and leaves hidden anchor fields untouched so that
subsequent cycles produce "sticky" dates (e.g. Jan 30 → Feb 28 → Mar 30).

## Motivation

Many tracked activities recur on a fixed cadence — weekly chores, monthly
bills, yearly renewals. Today the user has to re-create or manually re-open
such tickets and re-enter dates. Recurrence folds that loop into completion.

## Data model

Four new nullable columns on `tickets`:

| Column | Type | Meaning |
|---|---|---|
| `recurrence_count` | `INTEGER` | Number of units per cycle (`3` in "every 3 weeks"). Must be > 0 when set. |
| `recurrence_unit` | `TEXT` | One of `'day'`, `'week'`, `'month'`, `'year'`. |
| `start_time_anchor` | `TIMESTAMPTZ` | Original user-intended `start_time`; the "master" from which sticky cycles derive. |
| `due_date_anchor` | `TIMESTAMPTZ` | Same for `due_date`. |

### Database constraints

- `recurrence_count > 0` when set
- `recurrence_unit IN ('day','week','month','year')` when set
- Both `recurrence_count` and `recurrence_unit` NULL or both NOT NULL

### Cross-field invariants (enforced in Go for better error messages)

- If recurrence is set, at least one of `start_time` or `due_date` must be set.
- If recurrence is set AND `start_time` is set, `start_time_anchor` must be
  set. Same for `due_date` / `due_date_anchor`.
- If `start_time` and `due_date` are both set, `due_date` must be after
  `start_time`.

### Struct / wire / YAML changes

- `internal/tickets.Ticket` gains the four fields.
- `api/ticket.proto` gains four optional fields on `Ticket`:
  `recurrence_count` (int64), `recurrence_unit` (string),
  `start_time_anchor` (int64 nanos), `due_date_anchor` (int64 nanos).
- `slowmo/tickets.Ticket` and `ticket.AToTicket` round-trip the four fields.
- `slowmo/sync.FileTicket` gains `recurrence_count` and `recurrence_unit`
  only. Anchors are **not** serialized — they are server-owned scheduling
  state.

## Anchor lifecycle

Anchors are hidden scheduling state, set and maintained by the server inside
`internal/tickets`. Users do not edit them directly.

**On `CreateTicket`:**
- Recurrence set + `start_time` set ⇒ `start_time_anchor := start_time`.
- Recurrence set + `due_date` set ⇒ `due_date_anchor := due_date`.

**On `UpdateTicket`** (in order, applied to the post-merge ticket, before
the recurrence trigger check). All references to `start_time` / `due_date`
below mean their post-merge values; "old" means the value loaded from the
database before the merge.

1. Recurrence is set in the merged ticket but was nil in the old ticket ⇒
   snapshot anchors from the merged `start_time` / `due_date`.
2. Recurrence is nil in the merged ticket ⇒ clear both anchors.
3. Recurrence is set in both old and merged AND merged `start_time` differs
   from old `start_time` ⇒ `start_time_anchor := merged start_time`. The
   user is retargeting; their new value becomes the new intent. Same rule
   for `due_date`.
4. Otherwise anchors stay put.

**On the recurrence trigger itself:** `start_time` / `due_date` are rewritten
to the next future occurrence; anchors are **not** touched. That's the whole
point — the anchor is what gives the next cycle its sticky day-of-month.

## The recurrence trigger

Lives inside `internal/tickets.UpdateTicket`, after the old/new merge and
before the SQL write.

**Fires iff all three hold:**
1. `oldTicket.CompletedAt == nil`
2. `mergedTicket.CompletedAt != nil`
3. `mergedTicket.RecurrenceCount != nil`

That is, the transition `nil → non-nil` on `completed_at`, combined with an
active recurrence. Setting `completed_at` from one non-nil value to another
is a no-op. Clearing `completed_at` never triggers.

**Logic** (pseudocode, server clock = `time.Now()`):

```
interval = (RecurrenceCount, RecurrenceUnit)

// Find smallest N >= 1 such that every set anchor lands strictly after now.
for n := 1; ; n++ {
    startOK := StartTimeAnchor == nil || advance(StartTimeAnchor, n, interval).After(now)
    dueOK   := DueDateAnchor   == nil || advance(DueDateAnchor,   n, interval).After(now)
    if startOK && dueOK { break }
}

if StartTimeAnchor != nil { StartTime = advance(StartTimeAnchor, n, interval) }
if DueDateAnchor   != nil { DueDate   = advance(DueDateAnchor,   n, interval) }
CompletedAt = nil
Priority    = nil
Order       = nil
// Anchors untouched.
```

Both fields advance by the **same** `N` — the largest N either field
requires — so the relative offset between `start_time` and `due_date` is
preserved across cycles.

**`advance(anchor, n, interval)`:**
- `day`: `anchor.AddDate(0, 0, n*count)`
- `week`: `anchor.AddDate(0, 0, 7*n*count)`
- `month`: `addMonthsClamped(anchor, n*count)`
- `year`: `addYearsClamped(anchor, n*count)`

`addMonthsClamped` rolls year/month forward by the requested number of
months, then clamps the day to the last day of the target month if it
overflows (Jan 30 + 1 month → Feb 28, not Mar 2). The hour/minute/second and
location components are preserved.

`addYearsClamped` adds years, clamping only the Feb 29 → non-leap-year case
to Feb 28. All other dates are unaffected.

**Loop cost** is `O(N)` in the number of cycles needed. For realistic
intervals this is trivial (a daily ticket ignored for 2 years = 730
iterations of cheap arithmetic). A closed-form solve is possible but YAGNI.

**Write path:** when recurrence fires, the SQL `UPDATE` writes the
post-recurrence values (shifted `start_time`/`due_date`, cleared
`completed_at`/`priority`/`order`). The user-supplied `completed_at` is
discarded. Anchor columns are written unchanged. Everything happens in a
single UPDATE — no separate transaction.

## Validation

New helper `validateTicket(t *Ticket) error` in `internal/tickets`, called by
both `CreateTicket` and `UpdateTicket` before any SQL write. Typed sentinel
errors (like the existing `ErrCycleDetected`) so gRPC / web / sync layers can
map them to surface messages.

- `ErrRecurrenceIncomplete` — `recurrence_count` and `recurrence_unit` must
  be both set or both nil.
- `ErrRecurrenceNonPositive` — `recurrence_count` must be >= 1.
- `ErrRecurrenceUnitInvalid` — `recurrence_unit` must be in the enum set.
- `ErrRecurrenceNeedsAnchor` — if recurrence is set, at least one of
  `start_time` / `due_date` must be set.
- `ErrDueBeforeStart` — if both `start_time` and `due_date` are set,
  `due_date` must be strictly after `start_time`. (Lifts the existing rule
  out of the sync layer into the shared validator.)

`FileTicket.validate` in `slowmo/sync` gets a mirror of the recurrence
structural checks (unit in enum, count > 0, both-or-neither) so users get
immediate feedback during YAML editing without waiting for a server round
trip.

## Web form

`web/templates/ticket_form.html` gains three inputs:

- `start_time` — `<input type="datetime-local" name="start_time">`
- `due_date` — `<input type="datetime-local" name="due_date">`
- recurrence pair:
  - `<input type="number" name="recurrence_count" min="1">`
  - `<select name="recurrence_unit">` with options `day|week|month|year`

An empty number clears recurrence (and the unit is treated as nil regardless
of what the select happens to be set to). A non-empty number with no unit is
a user error and surfaces via the server-side validator.

`web/handlers.go` `createTicket` and `updateTicket`:
- Parse `datetime-local` (`YYYY-MM-DDTHH:MM`) with `time.ParseInLocation`
  using `time.Local`. Matches the handlers' existing use of `time.Now()`;
  the web layer has no per-user timezone infrastructure today.
- Parse `recurrence_count` with `Sscanf("%d")`. If the count is nil, also
  set `recurrence_unit` to nil — never forward a stale unit alongside an
  absent count, otherwise the both-or-neither invariant trips on round-trip.
- Validate `recurrence_unit` against the enum set client-side (i.e., before
  reaching `validateTicket`) so the user gets a fast-fail rather than a
  generic server error.
- Cross-field validation (`needs anchor`, etc.) is delegated to
  `internal/tickets.validateTicket` via the existing `UpdateTicket` /
  `CreateTicket` error return. Handlers surface the error as a form error.

## gRPC layer

`api/ticket.proto` adds four optional fields:

```
optional int64 recurrence_count = 14;
optional string recurrence_unit = 15;
optional int64 start_time_anchor = 16;
optional int64 due_date_anchor = 17;
```

Regenerate `ticket.pb.go` / `ticket_grpc.pb.go`. `ticketToA` / `aToTicket` in
`api/ticket_handler.go` round-trip all four fields; anchors are treated as
nanoseconds identically to the existing timestamps.

## YAML sync

`slowmo/sync.FileTicket` gains:

```go
RecurrenceCount *int64 `yaml:"recurrence_count,omitempty"`
RecurrenceUnit  string `yaml:"recurrence_unit,omitempty"`
```

`apiToFileTicket` reads recurrence from the API ticket. `FileTicketToAPI`
writes them back. Anchors are not serialized; the sync round-trip leaves
them server-owned.

## Testing

### Integration (`-tags integrationTest`, new file `internal/tickets/recurrence_test.go`)

- Create with recurrence and no start/due → validation error.
- Create with recurrence + `start_time` → `start_time_anchor` equals
  `start_time`.
- Create with recurrence + `due_date` → `due_date_anchor` equals
  `due_date`.
- Complete a non-recurring ticket → `completed_at` remains set.
- Complete a recurring daily ticket with past `start_time` → `start_time`
  advances to first future day; `completed_at`, `priority`, `order` cleared;
  anchor unchanged.
- Sticky month: anchor = Jan 30, interval = 1 month. Complete on Feb 1 →
  `start_time` = Feb 28, anchor = Jan 30. Complete on Mar 1 → `start_time` =
  Mar 30.
- Leap year: anchor = 2024-02-29, interval = 1 year. Complete on 2024-03-01
  → `start_time` = 2025-02-28, anchor = 2024-02-29. Complete on 2025-03-01 →
  2026-02-28. Complete on 2028-02-01 → 2028-02-29.
- Both `start_time` and `due_date` set, interval = 1 week, completed far in
  the past → both advance by the same N; relative gap preserved.
- Completing via changing `completed_at` from one non-nil value to another
  → no recurrence fire.
- Editing `start_time` manually while recurrence is active → anchor updates
  to the new `start_time`.
- Clearing recurrence on update → both anchors cleared.
- Ticket with only `due_date` set (no `start_time`) → on completion only
  `due_date` advances; `start_time` stays nil.

### Unit tests (`internal/tickets/recurrence.go` companion test)

- `addMonthsClamped` across month-length boundaries, leap years, year
  rollover, and no-op cases (day <= 28).
- `addYearsClamped` for Feb 29 into non-leap years and the pass-through
  cases.

### Web handler tests

- Form submission with a full recurrence + `start_time` round-trips into the
  database correctly.
- Form submission with recurrence count but no unit surfaces a form error.
- Form submission with recurrence but no start/due surfaces the
  `ErrRecurrenceNeedsAnchor` error.

### YAML sync tests

- `FileTicket` round-trip preserves `recurrence_count` / `recurrence_unit`.
- Anchors are absent from YAML output even when set on the API ticket.
- `validateFileTicket` rejects malformed recurrence.

## Files touched

| File | Change |
|---|---|
| `internal/migrations/15_add_recurrence_to_tickets.up.sql` | New: 4 columns + CHECK constraints |
| `internal/migrations/15_add_recurrence_to_tickets.down.sql` | New: drop 4 columns |
| `internal/tickets/ticket.go` | 4 struct fields; column list + INSERT + UPDATE; call `validateTicket`; fire recurrence trigger |
| `internal/tickets/recurrence.go` | New: `advance`, `addMonthsClamped`, `addYearsClamped`, `applyRecurrence` |
| `internal/tickets/validate.go` | New: `validateTicket` + sentinel errors |
| `internal/tickets/recurrence_test.go` | New: integration + unit tests |
| `api/ticket.proto` | 4 new optional fields |
| `api/ticket.pb.go`, `ticket_grpc.pb.go` | Regenerated |
| `api/ticket_handler.go` | `ticketToA` / `aToTicket` round-trip 4 fields |
| `slowmo/tickets/ticket.go` | Struct + `AToTicket` round-trip |
| `slowmo/sync/marshal.go` | `FileTicket` gains 2 fields; validation |
| `slowmo/sync/marshal_test.go` | Round-trip + validation tests |
| `web/templates/ticket_form.html` | 3 new inputs (start_time, due_date, recurrence pair) |
| `web/handlers.go` | `createTicket` / `updateTicket` parse new fields |

## Non-goals

- CLI flags for recurrence (set via YAML sync or web form).
- Per-user timezone handling in the web form (server-local time).
- Calendar-aligned recurrences beyond day/week/month/year ("every Tuesday",
  "first business day of month").
- Closed-form N solve; the `O(N)` loop is adequate for realistic intervals.
- Surfacing recurrence metadata on the TUI display.
- Exposing anchor fields in YAML sync.

## Open questions

None at time of writing.
