# Report Definitions — Design

## Overview

Replace the on-demand `slowmo report` command with persistent **report
definitions** stored server-side. A report is a named collection of ticket
entries; each entry pairs one ticket with a `style` (`total` or `average`), a
`metric` (`time` or `amount`), a rolling `period` (`day`/`week`/`month`/
`year`), and a numeric `goal`.

Reports are managed through an interactive CLI: `slowmo report create`,
`slowmo report list`, `slowmo report delete`. They are **executed
automatically** during `slowmo sync pull`, with one Markdown file written per
report under `<data-dir>/reports/<name>.md`.

The existing `slowmo report` command, the `Totals` gRPC, and the surrounding
`report_handler` and `slowmo/reports/ticket_totals.*` code are removed. The
proven aggregation logic in `internal/tickets/report.go` (`GetTotals`) is
reused unchanged by the new `RunReports` RPC.

## Motivation

The current `slowmo report` requires retyping ticket IDs, time ranges, and
report types on every invocation. Users want to define a recurring view once
("how am I tracking against my targets?") and have it refreshed alongside
ticket data. Showing goals next to actuals turns the report from a log into a
dashboard.

## User-facing behavior

### CLI

```
slowmo report create
slowmo report list
slowmo report delete <name>
```

#### `create`

Fully interactive. The flow:

1. `Report name:` — must be unique for the user. Validated as
   `^[a-z0-9][a-z0-9-]*$` so the name is safe to use as a filename.
2. Loop, adding one entry at a time:
   - `Ticket:` — uses the existing `pickTicket()` TUI from
     `slowmo/cmd/start.go`/`report.go`.
   - `Metric: [t]ime / [a]mount`
   - `Style: [t]otal / [a]verage`
   - `Period: [d]ay / [w]eek / [m]onth / [y]ear`
   - `Goal: <number>` — interpreted as hours when `metric=time`, raw value
     when `metric=amount`.
   - `Add another entry? [y/N]`
3. Final confirmation: `Save report '<name>' with <N> entries? [Y/n]`.

A report must have at least one entry; the server rejects an empty report. A
Ctrl-C at any prompt aborts without saving (matches existing
`ErrSelectionCanceled` handling).

#### `list`

Prints one line per report:

```
weekly-review  (3 entries)
quarterly       (5 entries)
```

Sorted alphabetically by name.

#### `delete`

```
slowmo report delete weekly-review
```

Confirms (`Delete report 'weekly-review'? [y/N]`) and removes the definition
server-side. The local Markdown file is **not** removed immediately — the next
`sync pull` notices the report is gone and moves the file to
`<data-dir>/reports/.trash/<name>_<unix-nano>.md`. This matches the
definition-driven cleanup model used for tickets.

### Sync pull integration

`slowmo sync pull` gains a final phase, after ticket data is written and
removed tickets are trashed:

1. Call `ReportServ.RunReports`.
2. Ensure `<data-dir>/reports/` exists.
3. For each `ExecutedReport`, render Markdown and write to
   `<data-dir>/reports/<name>.md`.
4. Trash any local report file whose name no longer appears in the response,
   moving it to `<data-dir>/reports/.trash/<name>_<unix-nano>.md`.
5. Update sync state with the set of known report names.

If `RunReports` fails, the error is logged and `sync pull` returns the error
*after* tickets have already been written — tickets and reports are
independent; ticket data should not be discarded because reports failed.

### Markdown output

```markdown
# weekly-review

_Generated 2026-04-28T14:30:00-04:00_

| Ticket            | Metric | Style   | Period | Value      | Goal    | Δ          |
|-------------------|--------|---------|--------|------------|---------|------------|
| Tckt-1 (a1b2c3d4) | time   | total   | month  | 87:30      | 100:00  | -12:30     |
| Tckt-2 (e5f6g7h8) | amount | average | week   | 12.50/day  | 20.00   | -7.50/day  |
```

Formatting rules:

- `Ticket` column: `<description> (<short-id>)` where `short-id` is the
  last 8 chars of the ticket UUID (matches `slowmo/sync.ShortID`).
- `Value`:
  - `total` + `time` → `h:mm` (via the existing `formatHoursMinutes`).
  - `total` + `amount` → `%.2f`.
  - `average` + `time` → `h:mm/day`.
  - `average` + `amount` → `%.2f/day`.
- `Goal` formatted by metric: time as `h:mm`, amount as `%.2f`.
- `Δ` is `value − goal`, formatted in the same units as `Value`. Negative
  values render with a leading `-`. For `average`, the goal is treated as a
  per-day target, so Δ is per-day too.

The `average` style means "per-day average over the rolling window." A
`week` entry with `goal 20` is read as "I want to log 20 (in metric units)
per day, averaged over the last 7 days." The goal is *per-day*.

## Architecture

### Data model

Two new tables, added in migrations
`16_create_reports.up.sql` / `.down.sql`:

```sql
CREATE TABLE reports (
    id          UUID PRIMARY KEY,
    user_id     UUID NOT NULL REFERENCES users(id),
    name        TEXT NOT NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (user_id, name),
    CHECK (name ~ '^[a-z0-9][a-z0-9-]*$')
);

CREATE TABLE report_entries (
    id          UUID PRIMARY KEY,
    report_id   UUID NOT NULL REFERENCES reports(id) ON DELETE CASCADE,
    ticket_id   UUID NOT NULL REFERENCES tickets(id),
    "order"     DOUBLE PRECISION NOT NULL,
    metric      TEXT NOT NULL CHECK (metric IN ('time', 'amount')),
    style       TEXT NOT NULL CHECK (style IN ('total', 'average')),
    period      TEXT NOT NULL CHECK (period IN ('day', 'week', 'month', 'year')),
    goal        DOUBLE PRECISION NOT NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_report_entries_report_id ON report_entries(report_id);
CREATE INDEX idx_report_entries_ticket_id ON report_entries(ticket_id);
```

Notes:
- `reports.name` is unique *per user*, not globally.
- `"order"` is a float so entries can be reordered by inserting between
  values, mirroring `tickets."order"`.
- `report_entries.report_id` cascades on delete so dropping a report cleans
  up its entries.
- `report_entries.ticket_id` has **no** `ON DELETE` clause: deleting a
  referenced ticket fails until the report entry is removed. Matches the
  existing `tickets.parent_id` behavior. If this proves annoying we can
  switch to `ON DELETE CASCADE` later.

### gRPC — new `ReportServ`

The existing `ReportServ.Totals` RPC, all `report.proto` messages
(`TotalsQuery`, `TotalReports`, `TotalReport`, `Total`),
`api/report_handler.go`, and `api/report_handler_test.go` are deleted.

New `api/report.proto`:

```proto
syntax = "proto3";
package api;
option go_package = "git.sr.ht/~mr_mattr/slowmonster/api";

service ReportServ {
  rpc CreateReport(CreateReportRequest) returns (Report) {}
  rpc ListReports(ListReportsRequest) returns (Reports) {}
  rpc DeleteReport(DeleteReportRequest) returns (DeleteReportResponse) {}
  rpc RunReports(RunReportsRequest) returns (ExecutedReports) {}
}

message CreateReportRequest {
  string name = 1;
  repeated ReportEntry entries = 2;
}

message ListReportsRequest {}

message DeleteReportRequest {
  string name = 1;
}

message DeleteReportResponse {}

message RunReportsRequest {}

message Report {
  string id = 1;
  string name = 2;
  repeated ReportEntry entries = 3;
}

message Reports {
  repeated Report reports = 1;
}

message ReportEntry {
  string id = 1;
  string ticket_id = 2;
  string metric = 3;   // "time" | "amount"
  string style = 4;    // "total" | "average"
  string period = 5;   // "day" | "week" | "month" | "year"
  double goal = 6;
}

message ExecutedReports {
  repeated ExecutedReport reports = 1;
}

message ExecutedReport {
  string name = 1;
  int64 generated_at = 2;       // unix nanos
  repeated ExecutedEntry entries = 3;
}

message ExecutedEntry {
  string ticket_id = 1;
  string ticket_description = 2;
  string metric = 3;
  string style = 4;
  string period = 5;
  double goal = 6;
  double value = 7;             // total or per-day average, in metric's native units (hours for time)
}
```

`CreateReport` assigns IDs server-side and assigns `order` from request order.
`RunReports` executes *all* of the caller's reports at the call's wall-clock
time and returns them in a single response.

### Layer-by-layer changes

| Layer | Change |
|-------|--------|
| `internal/migrations/16_create_reports.{up,down}.sql` | **New** — tables above. |
| `internal/reports/report.go` | **New** — `Report`, `Entry` structs; CRUD against `reports`/`report_entries`. |
| `internal/reports/run.go` | **New** — `RunAll(ctx, userID)`: loads defs, calls `tickets.GetTotals` per entry with computed window, returns `[]ExecutedReport`. |
| `internal/reports/validate.go` | **New** — name regex, metric/style/period enum checks. |
| `internal/tickets/report.go` | **No change.** `GetTotals` reused as-is. |
| `api/report.proto` + generated `report.pb.go`, `report_grpc.pb.go` | **Replaced** — old messages removed; new messages above. |
| `api/report_handler.go` + `_test.go` | **Replaced** — implements `CreateReport`/`ListReports`/`DeleteReport`/`RunReports`, delegates to `internal/reports`. |
| `slowmo/cmd/report.go` | **Rewritten** — `newReportCmd` becomes a parent with `create`/`list`/`delete` subcommands. |
| `slowmo/reports/ticket_totals.go` + `_test.go` | **Deleted.** |
| `slowmo/reports/markdown.go` + `_test.go` | **New** — render `ExecutedReport` to Markdown bytes; golden-file tested. |
| `slowmo/client/reports.go` | **Replaced** — methods `CreateReport`, `ListReports`, `DeleteReport`, `RunReports` (replaces `TicketTotals`). |
| `slowmo/sync/pull.go` | **Modified** — after ticket trashing, run reports phase. |
| `slowmo/sync/paths.go` | **Modified** — add `ReportsDir`, `ReportPath`, `ReportsTrashDir`. |
| `slowmo/sync/state.go` | **Modified** — track known report names so we know what to trash on next pull. |
| `slowmo/ui/*` | **Modified** — add `PromptChoice(label, options)` and `PromptFloat(label)` if not already present, used by `create`. |
| `cmd/server/main.go` | **No change** — `RegisterReportServServer(grpcServer, &s)` stays; the `Server` type now implements the new methods. |

### Backend execution (`internal/reports/run.go`)

For each entry, `RunAll` computes a rolling window anchored at `time.Now()`:

| period | duration | day count |
|--------|----------|-----------|
| day    | 24h      | 1         |
| week   | 168h     | 7         |
| month  | 720h     | 30        |
| year   | 8760h    | 365       |

Then per entry:

- **`total` style:** call
  `tickets.GetTotals(ctx, userID, []uuid.UUID{ticketID}, start, end, "total")`.
  The result is a single `TicketTotals`. `value =`
  - `TimeTotal` if `metric == "time"`,
  - `AmountTotal` if `metric == "amount"`.
- **`average` style:** same `GetTotals` call, then `value = total / dayCount`
  (where `dayCount` is the integer from the table above).

Reusing `GetTotals` gets subtree rollup for free via its existing recursive
CTE. Tickets with no activity in the window yield `value = 0` — the row is
still rendered so the user sees the gap against their goal.

`RunAll` returns one `ExecutedReport` per definition. Each `ExecutedReport`
carries the `generated_at` timestamp shared by all of its entries (same
wall-clock anchor for all entries within one call).

### CLI (`slowmo/cmd/report.go`)

`newReportCmd()` becomes a parent command with three subcommands. Skeleton:

```go
func newReportCmd() *cobra.Command {
    cmd := &cobra.Command{
        Use:   "report",
        Short: "manage report definitions",
    }
    cmd.AddCommand(
        newReportCreateCmd(),
        newReportListCmd(),
        newReportDeleteCmd(),
    )
    return cmd
}
```

`newReportCreateCmd()`:
- Walks the prompt sequence above, building a `[]*api.ReportEntry`.
- Validates name client-side (regex match) before sending; server validates
  again.
- On confirm, calls `app.Client.CreateReport(name, entries)`.
- Prints the created report's ID + entry count.

`newReportListCmd()`:
- Calls `app.Client.ListReports()`.
- Prints `<name>  (<n> entries)`, one per line.

`newReportDeleteCmd()`:
- Takes `<name>` as a positional arg.
- Confirms via `app.UI`, then calls `app.Client.DeleteReport(name)`.

The interactive prompts use `app.UI.Prompt`-style helpers, adding new
helpers in `slowmo/ui` only if they don't already exist.

### Sync (`slowmo/sync/pull.go`, `state.go`, `paths.go`)

After `trashRemovedTickets` and before `state.Save`:

```go
executed, err := c.RunReports(&api.RunReportsRequest{})
if err != nil {
    return fmt.Errorf("running reports: %w", err)
}

if err := writeReports(baseDir, executed, state); err != nil {
    return fmt.Errorf("writing reports: %w", err)
}
```

`writeReports`:
1. `os.MkdirAll(ReportsDir(baseDir), 0o700)`.
2. Track `serverReportNames := map[string]bool{}`.
3. For each `ExecutedReport`: render Markdown, `os.WriteFile(ReportPath(...),
   data, 0o600)`, set `serverReportNames[name] = true`,
   `state.SetReport(name)`.
4. For each name in `state.Reports` not in `serverReportNames`:
   `os.Rename(...)` to `<reports>/.trash/<name>_<ns>.md`,
   `state.RemoveReport(name)`.

`PullClient` interface gains a `client.ReportClient` constraint so the
existing `Pull` signature still composes.

### Sync state

`State.Reports` is added: `map[string]int64` keyed by report name, value =
nanos of last successful write (parallel to `State.Tickets`). The state file
format is YAML-ish; adding a new top-level key is backward-compatible with
existing state files (missing key decodes as nil).

## Testing

### Backend integration (real Postgres, `-tags integrationTest`)

`internal/reports/report_test.go`:
- Create / list / delete round-trip; name uniqueness per user; cross-user
  isolation; `ON DELETE CASCADE` drops entries on report delete.
- Name validation: reject uppercase, spaces, leading hyphen, empty,
  underscores.
- Entry validation: reject unknown `metric` / `style` / `period`; reject
  `ticket_id` not owned by the caller.

`internal/reports/run_test.go`:
- Seed a user with a parent ticket and a child ticket; insert known
  time/amount rows at fixed offsets (1h, 3d, 20d, 200d ago).
- Define a report covering each `(metric × style × period)` cell that
  exercises the rollup.
- Assert each `ExecutedEntry.value` against hand-computed expectations.
- Assert subtree rollup: parent ticket's `value` includes the child's logged
  hours/amounts.
- Assert per-day division: `average` value equals `total ÷ N` for each
  period's `N`.
- Assert empty-window case: an entry with no activity yields `value = 0` and
  is still returned in the response.

### gRPC handler tests

`api/report_handler_test.go` (replacing the existing one):
- `CreateReport` happy path; rejects duplicate name with `AlreadyExists`;
  rejects entry referencing another user's ticket with `InvalidArgument`.
- `ListReports` returns only the caller's reports.
- `DeleteReport` happy path; deleting nonexistent name returns `NotFound`;
  cascade verified by querying entries afterward.
- `RunReports` returns one `ExecutedReport` per definition for the caller;
  ticket descriptions populated; values computed.

### CLI tests

`slowmo/cmd/report_test.go` (new):
- Drive the create flow via a scripted UI double; assert the resulting
  `CreateReportRequest` payload is correct.
- Validate prompt re-asks on bad input (e.g., bad metric letter, non-numeric
  goal, malformed name).
- `list` and `delete` smoke tests against a fake `ReportClient`.

`slowmo/reports/markdown_test.go` (new):
- Golden-file test: feed an `ExecutedReport` with all four
  `(style × metric)` value combinations; assert the rendered Markdown
  matches a fixture, including time-as-`h:mm`, amount-as-`%.2f`, `/day`
  suffix on averages, and signed Δ formatting.

`slowmo/sync/pull_test.go` (modified):
- Existing tests still pass.
- New case: `RunReports` returns two reports; assert both files written
  under `reports/` and that a previously-known report no longer in the
  response is moved to `reports/.trash/`.

## Edge cases

- **Empty report at create:** rejected at the server with
  `InvalidArgument`. CLI's confirmation step requires at least one entry
  before reaching it.
- **Ticket deleted after report created:** `report_entries.ticket_id` has
  no `ON DELETE` clause. Deleting a referenced ticket fails until the
  report entry (or whole report) is removed first. Matches the existing
  `tickets.parent_id` rule.
- **Period anchored to `now`:** `RunReports` uses `time.Now()` server-side.
  The `generated_at` field returned is what the Markdown header prints, so
  the timestamp the user sees is the one that defined the windows.
- **Same ticket, same metric, same period appearing twice:** allowed.
  Useful for showing both `total` and `average` of the same ticket+window
  pair.
- **DST inside a window:** windows are fixed durations (24h × N),
  unaffected by DST. Per-day denominators are integers (1/7/30/365).
  Consistent with the existing `average` report.
- **Markdown filename collisions:** name uniqueness per user plus the
  `[a-z0-9-]+` regex makes filenames safe.
- **User edits the local Markdown:** they shouldn't, but if they do, the
  next pull overwrites the file (these are derived artifacts).
- **Trash directory inside `reports/`:** lives at
  `<data-dir>/reports/.trash/`. The existing ticket trash at
  `<data-dir>/slowmo/tickets/.trash/` is unrelated; reports get their own
  trash sibling so a future operation that walks the reports tree doesn't
  accidentally pick up trashed files.
- **`RunReports` failure during pull:** ticket data has already been
  written and trashed. `Pull` surfaces the report error to the caller but
  does not roll back ticket changes. Reports and tickets are independent
  concerns.
- **Pipe characters in ticket descriptions:** the Markdown renderer
  escapes `|` as `\|` in the `Ticket` column so a description like
  `"build a|b"` does not break the table.

## Non-goals

- Editing existing reports. Re-create instead. (May revisit later.)
- A web UI for reports.
- Calendar-aligned periods ("current month so far"). Rolling only.
- Configurable period counts (e.g., "3 weeks"). Fixed enum:
  1×{day,week,month,year}.
- Goals expressed as ranges or upper/lower bounds.
- Notifications, alerts, or scheduled execution outside `sync pull`.
- A `slowmo report show <name>` command. The Markdown file on disk is the
  artifact.
- Sharing reports between users.

## Open questions

None at time of writing.
