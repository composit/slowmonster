# Average Report Type — Design

## Overview

Add a new `average` value to the `slowmo report --type` flag. For each selected
ticket, it shows the total and per-day average of logged **time** and
**amounts** over three rolling windows ending at an anchor time: last 1 day,
last 7 days, last 30 days.

## Motivation

The existing report types (`total`, `daily`, `weekly`, `monthly`) answer "what
did I log between these two dates, bucketed how?" They do not answer "what is
my current throughput per day over recent history." Users want a quick read on
trend without picking explicit date ranges.

## User-facing behavior

### CLI

```
slowmo report --type average [--ticket-ids …] [--end 2026-04-22T17:00:00]
```

- `--type average` selects the new mode.
- `--ticket-ids` works identically to other types (comma-separated; empty
  triggers the interactive picker).
- `--end` is honored as the window **anchor**. If omitted, defaults to
  `time.Now()` in the UI location — identical to the existing default at
  `slowmo/cmd/report.go:53-55`.
- `--start` is **silently ignored** for `--type average`. The three windows
  are computed purely from the anchor.
- `--type` help text updated to list `average` alongside the existing types.

### Windows

Rolling windows of fixed wall-clock duration, anchored at `anchor`:

| Label | Range                          | Denominator |
|-------|--------------------------------|-------------|
| `1d`  | `anchor - 24h`  → `anchor`     | 1           |
| `7d`  | `anchor - 168h` → `anchor`     | 7           |
| `30d` | `anchor - 720h` → `anchor`     | 30          |

Denominators are fixed integers so "average" always means "total ÷ N full
days," unaffected by DST or partial days.

### Display

For each ticket with any activity in the 30d window:

```
<ticket-id> - <description>
Time:
  last 1d:  0:45 (avg 0:45/day)
  last 7d:  15:45 (avg 2:15/day)
  last 30d: 52:30 (avg 1:45/day)
Amount:
  last 1d:  12.50 (avg 12.50/day)
  last 7d:  87.50 (avg 12.50/day)
  last 30d: 375.00 (avg 12.50/day)
#################
```

- Time formatted via the existing `formatHoursMinutes`.
- Amount formatted as `%.2f`.
- The `Time:` / `Amount:` section header prints when the corresponding list is
  non-empty (different from today's rule, which checks the scalar
  `TimeTotal`/`AmountTotal`; those are zero under `average`).
- Tickets with zero activity across all three windows are not printed at all,
  matching existing report behavior.
- For tickets that appear in at least one window, all three window rows are
  rendered — missing windows padded with `Total=0` so the user always sees
  three rows in 1d → 7d → 30d order.

## Architecture

No changes to the gRPC wire format, server handler, or client. The existing
`api.TotalsQuery.ReportType` already carries arbitrary strings, and
`api.TotalReport.TimeTotals`/`AmountTotals` are repeated `{start, end, total}`
triples that fit the three-window shape naturally. Each window becomes one
triple; the display layer derives the window label and per-day average from
the range.

### Layer-by-layer changes

| Layer                                        | Change |
|----------------------------------------------|--------|
| `api/report.proto`, `report.pb.go`, `report_grpc.pb.go` | None |
| `api/report_handler.go`                      | None |
| `slowmo/client/reports.go`                   | None |
| `slowmo/cmd/report.go`                       | Help text + skip default `--start` when `--type average` |
| `slowmo/reports/ticket_totals.go`            | New rendering branch for `average` |
| `internal/tickets/report.go`                 | New `reportAverage` constant + `getAverages` dispatch |

### Backend (`internal/tickets/report.go`)

1. Add constant `reportAverage = "average"`.
2. Add package-level window list (source of truth):
   ```go
   var averageWindows = []struct {
       dur time.Duration
   }{
       {24 * time.Hour},
       {7 * 24 * time.Hour},
       {30 * 24 * time.Hour},
   }
   ```
3. In `GetTotals`, at the top: if `reportType == reportAverage`, dispatch to
   `getAverages(ctx, userID, ticketIDs, end)`. The `start` parameter is
   ignored.
4. `getAverages` orchestrates the three windows. For each window:
   - `windowStart = anchor - dur`, `windowEnd = anchor`.
   - Call `aggregateTotals(..., windowStart, windowEnd, reportTotal, results,
     timeCfg)`.
   - Call `aggregateTotals(..., windowStart, windowEnd, reportTotal, results,
     amountCfg)`.
5. Because the underlying `periodColumns` path for `reportTotal` emits the
   literal start/end as `period_start`/`period_end`, each row returned by the
   aggregate naturally carries the window bounds. Subtree rollup already
   happens inside `buildTotalsQuery` and applies unchanged.
6. `timeCfg` and `amountCfg` are currently defined as locals inside
   `GetTotals`. Hoist them out into a small helper (`timeAggCfg()`,
   `amountAggCfg()`) that both `GetTotals` and `getAverages` call, avoiding
   duplication.
7. After collecting all window results, for each ticket, pad `TimeTotals` to
   three rows in fixed 1d → 7d → 30d order **if and only if** the ticket has
   at least one non-zero time row across the three windows; apply the same
   rule to `AmountTotals` independently. This keeps "ticket has only
   amounts, no times" from rendering a spurious all-zero `Time:` block.
   Rows for missing windows are filled with `ReportTotal{StartTime:
   windowStart, EndTime: windowEnd, Total: 0}`.
8. `TimeTotal` and `AmountTotal` (the scalar aggregates) are left at zero
   under `average`. There is no single meaningful total across three
   overlapping windows; display suppression already handles the empty case.

### Display (`slowmo/reports/ticket_totals.go`)

1. Branch on `reportType == "average"` inside `TicketTotals`.
2. For `average`:
   - Print section header `Time:` iff `len(t.TimeTotals) > 0`.
   - Print section header `Amount:` iff `len(t.AmountTotals) > 0`.
   - For each row, render `last <label>: <total> (avg <avg>/day)`.
   - Label computed as `fmt.Sprintf("%dd", round(end.Sub(start).Hours()/24))`.
   - `avg = row.Total / days`, where `days = end.Sub(start).Hours() / 24`.
3. Non-average types keep their current rendering path unchanged.

### CLI (`slowmo/cmd/report.go`)

1. Update `--type` flag help to include `average`.
2. When `reportType == "average"`, do **not** default `--start` to the first
   of the current month. Pass `start = time.Time{}` (zero value) — the
   backend ignores it.
3. `--end` defaulting to `time.Now()` is unchanged and serves as the anchor.

## Testing

### Integration (requires `-tags integrationTest` and a real Postgres)

New file `internal/tickets/report_test.go` covering:

- Anchor = fixed test time. Insert time/amount entries at known offsets
  (30 minutes ago, 3 days ago, 20 days ago, 60 days ago).
- Assert the 1d window contains only the 30-min entry.
- Assert the 7d window contains the 30-min and 3-day entries.
- Assert the 30d window contains 30-min, 3-day, and 20-day entries; 60-day
  entry is excluded.
- Assert a parent ticket's 1d/7d/30d totals include a child ticket's times
  and amounts (subtree rollup).
- Assert that a ticket with no activity in any window does not appear in
  results.
- Assert that a ticket with time activity only in the 30d window receives
  three time rows — 1d and 7d padded to zero.
- Assert that a ticket with only amount entries (no times) receives three
  amount rows and zero time rows (no spurious all-zero `Time:` block).
- Assert that the `start` argument passed to `GetTotals` is ignored when
  `reportType == "average"` (pass a nonsense `start` far in the future; it
  must not affect output).

### Unit (display layer)

Extend `slowmo/reports/ticket_totals_test.go` with an `average` case:

- Construct a `TestReportClient` returning a single `TotalReport` with three
  canned `TimeTotals` entries (24h, 7d, 30d windows) and three `AmountTotals`
  entries.
- Capture `Displayf` output via a UI test double.
- Assert the output contains `last 1d:`, `last 7d:`, `last 30d:`, the word
  `avg`, and correctly formatted hours:minutes for a known total.

## Edge cases

- **Ticket with no activity in any window**: not printed. Matches existing
  types.
- **Ticket with activity in only some windows**: all three rows rendered,
  with 0-valued rows for missing windows.
- **Future anchor (`--end` in the future)**: honored as-is. Windows extend
  `anchor - Nd` → `anchor`, potentially including no data. No validation
  error.
- **`--start` passed with `--type average`**: silently ignored.
- **DST transition inside a window**: window is a fixed `time.Duration` (24h,
  168h, 720h). A "7-day" window may span 7×24 hours of wall clock including
  a 23h or 25h civil day. Denominator remains 7. Consistent with the
  "rolling windows" mental model.

## Non-goals

- Calendar-aligned windows (e.g., "current month so far").
- Configurable window sizes or a different set than {1, 7, 30}.
- Averages over only non-zero days (mean of active days rather than mean per
  calendar day).
- Wire-format changes or protobuf regeneration.

## Open questions

None at time of writing.
