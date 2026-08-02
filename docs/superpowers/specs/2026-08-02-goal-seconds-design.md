# Report goal entry formats + seconds storage — Design

Date: 2026-08-02
Branch: `goal-seconds`

## Problem

Report-line time goals and evaluated values are float **hours** end to end:
the `report_entries.goal` column, the gRPC `goal`/`value` fields, the MCP
tool surface, and the internal pipeline. Goal entry in the CLI is a bare
float (`promptFloat`), so "1 hour 30 minutes" must be typed as `1.5` and
"15 minutes" as `0.25`. Float hours are workable but the unit is implicit
and sub-hour goals are awkward to enter.

## Decision summary

1. **Storage and internal unit become seconds** for time-metric goals and
   values, end to end (Approach A). Hours exist only at display boundaries.
2. **Goal entry accepts richer formats**: bare decimal = hours (`2`, `1.5`),
   `H:MM` (`1:30`), and Go durations (`90m`, `2h`, `1h30m`, `1.5h`, `45s`).
3. **MCP keeps a numeric `goal` field**, now meaning seconds for time lines;
   tool descriptions explain the unit. No string-typed goal input.
4. **Storage splits the goal by metric**: `goal_seconds BIGINT` for time
   lines, `goal_amount DOUBLE PRECISION` for amount lines. The split is
   storage-only — the proto keeps its single `double goal` (interpreted via
   `metric`) and the Go domain keeps `Goal float64`.

Amount-metric lines keep fractional goals via their own column; time goals
become true integers at rest.

## 1. Schema migration

New migration `29_goal_seconds`:

`up.sql`:

```sql
ALTER TABLE report_entries
    ADD COLUMN goal_seconds BIGINT,
    ADD COLUMN goal_amount  DOUBLE PRECISION;

UPDATE report_entries SET goal_seconds = ROUND(goal * 3600) WHERE metric = 'time';
UPDATE report_entries SET goal_amount  = goal               WHERE metric = 'amount';

ALTER TABLE report_entries
    DROP COLUMN goal,
    ADD CONSTRAINT report_entries_goal_matches_metric CHECK (
        (metric = 'time'   AND goal_seconds IS NOT NULL AND goal_amount IS NULL) OR
        (metric = 'amount' AND goal_amount  IS NOT NULL AND goal_seconds IS NULL)
    );
```

`down.sql` reverses it: re-add `goal DOUBLE PRECISION`, populate from
`goal_seconds / 3600.0` (time) and `goal_amount` (amount), drop the two
columns and the constraint.

### Persistence mapping (`internal/reports/report.go`)

The domain type keeps a single `Goal float64`. The storage layer maps by
metric:

- **Write** (create/update line): time → `goal_seconds` (value cast to
  BIGINT), amount → `goal_amount`, the other column NULL.
- **Read**: one expression yields the domain value:
  `CASE metric WHEN 'time' THEN goal_seconds::DOUBLE PRECISION ELSE goal_amount END AS goal`.

### Validation

Time-line goals must be whole, non-negative seconds. `ValidateGoal(metric,
goal)` in `internal/reports/validate.go` enforces integral + `>= 0` for
`time` (all write paths — gRPC, MCP — pass through it). `ParseTimeGoal`
rounds to the nearest whole second, so CLI input always passes.

## 2. Aggregation returns seconds (`internal/tickets/report.go`)

`timeAggCfg`'s `sumExpr` drops the `/ 3600`:

```sql
SUM(EXTRACT(EPOCH FROM (COALESCE(ended_at, NOW()) - started_at)))
```

`TicketTotals.TimeTotal` and the per-window `ReportTotal.Total` entries for
time are now seconds. Doc comments on `TicketTotals`, `GetTotals`, and
`timeAggCfg` state the unit explicitly.

### Invoice boundary (`internal/invoice/invoice.go`)

Invoicing is the only consumer that wants hours. `BuildLines` converts at
its boundary:

```go
TimeHours: t.TimeTotal / 3600
```

Invoice output is byte-for-byte unchanged.

## 3. Reports pipeline (`internal/reports`)

- `Entry.Goal`, `ExecutedEntry.Goal`, `ExecutedEntry.Value` mean **seconds**
  (seconds per day for `average` style). Doc comments updated.
- `DeriveValue` and `Percent` are unit-agnostic — no logic change.
- `formatHoursMinutes` takes seconds: total minutes = `round(seconds / 60)`,
  then `H:MM` as today. `FormatValue`, `FormatGoal`, `FormatDelta` render
  identically to the current output.
- New parser next to the formatters (parse/format symmetry):

```go
// ParseTimeGoal parses a time goal into seconds.
// Accepted forms:
//   bare decimal — hours: "2" → 7200, "1.5" → 5400
//   H:MM         — "1:30" → 5400, "0:45" → 2700 (MM must be 00–59)
//   Go duration  — "90m", "2h", "1h30m", "1.5h", "45s" (time.ParseDuration)
// The result is rounded to the nearest whole second. Negative and
// unparseable inputs are rejected; zero is allowed (parity with the
// current promptFloat behavior).
func ParseTimeGoal(s string) (float64, error)
```

Precedence: try `H:MM` (contains a colon), then `time.ParseDuration`
(contains a letter), else bare decimal hours. Negative results from any
branch are an error.

## 4. Entry points

### CLI (`slowmo/cmd/report.go`)

Time-metric lines prompt via a new `promptTimeGoal` (same read/retry loop
shape as `promptFloat`, calling `reports.ParseTimeGoal`), with hint text:

```
Goal (e.g. 1:30, 90m, 2h, 1.5=hours):
```

Amount-metric lines keep `promptFloat` unchanged.

### MCP (`internal/mcpserver`)

- `goal` input/output fields stay `float64`; descriptions updated to state:
  seconds for `time` lines (e.g. 2 hours → 7200), plain number for `amount`.
- `formatRunReports` and `formatReportDetail` stop printing raw `%.2f` and
  use `reports.FormatValue` / `reports.FormatGoal`, so text output shows
  `1:30` instead of `5400.00` for time lines (amount lines keep `%.2f`
  via those same helpers).

## 5. API and docs

- `api/report.proto`: comments on `goal` / `value` fields updated to state
  seconds semantics for time-metric lines; `just generate` refreshes the
  generated files. No field or type changes.
- Web templates and sync report markdown render through the `FormatX`
  helpers — no changes beyond section 3.

## 6. Testing

- `format_test.go`: existing tables re-expressed with second inputs
  (rendered output unchanged); new `ParseTimeGoal` table covering every
  accepted grammar and rejections (`""`, `1:75`, `-2h`, `abc`, `1:3:0`).
- `run_test.go` / derive tests: unit expectations updated.
- `validate_test.go`: `ValidateGoal` cases — integral/non-negative enforced
  for time, fractional allowed for amount.
- Invoice tests: `TimeHours` still hours from seconds totals.
- Integration tests (`-tags integrationTest`) cover the seconds goal path
  through create → run, including the column split (time and amount lines
  round-trip through the right columns; the CHECK constraint holds).
- Gates: full test suite and `just lint` (golangci-lint + nilaway).

## 7. Deployment / compatibility

Wire semantics for `goal`/`value` change without a proto change, so old
clients silently disagree by 3600×. Single-user system; remediation:

1. `just deploy` (runs migration then restarts server — one step).
2. Reinstall the CLI immediately after: `just install`.
3. MCP clients need no action beyond the updated tool descriptions.

Down-migration plus old binaries restores the previous state cleanly.

## Out of scope

- Amount-metric goal entry (unchanged).
- Accepting string goal formats over MCP.
- The `getAverages` window-report path beyond inheriting the seconds unit.
- Storing evaluated values (still computed at run time, never stored).
