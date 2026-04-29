# Report Definitions Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Replace the on-demand `slowmo report` command with persistent server-side **report definitions** that are managed via interactive CLI (`create` / `list` / `delete`) and rendered to local Markdown files during `slowmo sync pull`.

**Architecture:** Two new tables (`reports`, `report_entries`) hold definitions per user. A new `internal/reports` package owns the data layer and a `RunAll(ctx, userID)` executor that reuses the proven `internal/tickets.GetTotals` aggregation (subtree rollup included) once per entry. The proto's old `Totals` RPC is replaced by a fresh `ReportServ` with `CreateReport`, `ListReports`, `DeleteReport`, and `RunReports`. The CLI swaps from a single `slowmo report` invocation to interactive subcommands. `slowmo sync pull` gains a final phase that calls `RunReports`, writes one Markdown file per report under `<data-dir>/reports/<name>.md`, and trashes any local report whose name no longer appears in the response.

**Tech Stack:** Go, pgx/v5, Cobra CLI, gRPC + protobuf, gopkg.in/yaml.v3 (for state file). Uses existing `slowmo/picker`, `slowmo/ui`, `slowmo/sync`, `internal/tickets`, `internal/database`, `internal/migrations` packages.

**Spec:** `docs/superpowers/specs/2026-04-28-report-definitions-design.md`

**Deferred scope:** DB integration tests for backend behavior (CRUD round-trip, cascade delete, `GetTotals` rollup against real data). The repo has no `//go:build integrationTest` harness despite the `just test-integration` target. Adding one is a separate plan. For this feature: unit-test pure logic (window math, value derivation, validation, Markdown rendering, prompt flow with a UI double) and verify backend behavior manually against the dev DB at the end (Task 10).

---

## File Structure

| File | Action | Responsibility |
|------|--------|----------------|
| `internal/migrations/16_create_reports.up.sql` | Create | Add `reports` and `report_entries` tables, indexes, updated_at triggers. |
| `internal/migrations/16_create_reports.down.sql` | Create | Drop the above. |
| `internal/reports/validate.go` | Create | Pure validators: `ValidateName`, `ValidateMetric`, `ValidateStyle`, `ValidatePeriod`. |
| `internal/reports/validate_test.go` | Create | Table-driven tests for the validators. |
| `internal/reports/report.go` | Create | `Report`, `Entry` structs and CRUD: `Create`, `List`, `Delete`. |
| `internal/reports/run.go` | Create | `Executed`, `ExecutedEntry` types; `RunAll` executor; `windowFor` helper. |
| `internal/reports/run_test.go` | Create | Pure tests for `windowFor` and `valueFor` derivation. |
| `api/report.proto` | Replace | New service: `CreateReport`, `ListReports`, `DeleteReport`, `RunReports`. |
| `api/report.pb.go` | Regenerate | Generated; do not hand-edit. |
| `api/report_grpc.pb.go` | Regenerate | Generated; do not hand-edit. |
| `api/report_handler.go` | Replace | Implements the four new RPCs against `internal/reports`. |
| `api/report_handler_test.go` | Replace | Conversion-function tests (proto ↔ internal). |
| `slowmo/client/reports.go` | Replace | `ReportClient` interface + `Session` methods for the four RPCs. |
| `slowmo/cmd/report.go` | Replace | `slowmo report` parent command + `create`/`list`/`delete` subcommands and prompt helpers. |
| `slowmo/cmd/report_test.go` | Create | Drive the create flow with a scripted UI double; smoke-test list/delete. |
| `slowmo/reports/markdown.go` | Create | Render an `api.ExecutedReport` to Markdown bytes. |
| `slowmo/reports/markdown_test.go` | Create | Golden-file test of all four `(style × metric)` combinations. |
| `slowmo/reports/ticket_totals.go` | Delete | Old report rendering — superseded. |
| `slowmo/reports/ticket_totals_test.go` | Delete | Old report tests — superseded. |
| `slowmo/sync/state.go` | Modify | Add `Reports map[string]int64`, `SetReport`, `RemoveReport`. |
| `slowmo/sync/paths.go` | Modify | Add `ReportsDir`, `ReportPath`, `ReportsTrashDir`. |
| `slowmo/sync/pull.go` | Modify | Add `client.ReportClient` to `PullClient`; run reports phase after ticket trashing. |
| `slowmo/sync/pull_test.go` | Create | Verify reports phase writes files and trashes removed reports. |
| `slowmo/testhelper/interactor.go` | Modify | Add `SetReadQueue` / `SetSelectQueue` for sequential prompts. |

---

## Task 1: Create migration files for `reports` and `report_entries`

**Files:**
- Create: `internal/migrations/16_create_reports.up.sql`
- Create: `internal/migrations/16_create_reports.down.sql`

The `update_updated_at()` PL/pgSQL function already exists from migration 10; we just attach a trigger to each new table.

- [ ] **Step 1: Write the up migration**

Create `internal/migrations/16_create_reports.up.sql`:

```sql
CREATE TABLE reports (
    id          UUID PRIMARY KEY,
    user_id     UUID NOT NULL REFERENCES users(id),
    name        TEXT NOT NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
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
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_report_entries_report_id ON report_entries(report_id);

CREATE TRIGGER set_updated_at BEFORE UPDATE ON reports
    FOR EACH ROW EXECUTE FUNCTION update_updated_at();

CREATE TRIGGER set_updated_at BEFORE UPDATE ON report_entries
    FOR EACH ROW EXECUTE FUNCTION update_updated_at();
```

- [ ] **Step 2: Write the down migration**

Create `internal/migrations/16_create_reports.down.sql`:

```sql
DROP TRIGGER IF EXISTS set_updated_at ON report_entries;
DROP TRIGGER IF EXISTS set_updated_at ON reports;
DROP INDEX IF EXISTS idx_report_entries_report_id;
DROP TABLE IF EXISTS report_entries;
DROP TABLE IF EXISTS reports;
```

- [ ] **Step 3: Verify the migration applies cleanly**

Bring up dev and run the migration container.

```bash
just dev
```

Expected: `migrate` container exits 0; `server` starts. If the migrate container fails, fix the SQL and retry.

In another terminal:

```bash
podman compose --file dev/docker-compose.yml exec -T db \
    psql -U slowmonster -d slowmonster -c '\d reports' -c '\d report_entries'
```

Expected: both tables print their column definitions, including the CHECK and FK constraints.

- [ ] **Step 4: Commit**

```bash
git add internal/migrations/16_create_reports.up.sql internal/migrations/16_create_reports.down.sql
git commit -m "add reports and report_entries tables"
```

---

## Task 2: Pure validators in `internal/reports/validate.go`

**Files:**
- Create: `internal/reports/validate.go`
- Create: `internal/reports/validate_test.go`

- [ ] **Step 1: Write the failing test**

Create `internal/reports/validate_test.go`:

```go
package reports_test

import (
	"errors"
	"testing"

	"git.sr.ht/~mr_mattr/slowmonster/internal/reports"
)

func TestValidateName(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		input   string
		wantErr error
	}{
		{"simple", "weekly", nil},
		{"with hyphens", "weekly-review", nil},
		{"digits ok", "q1-2026", nil},
		{"starts with digit ok", "1-foo", nil},
		{"empty rejected", "", reports.ErrInvalidName},
		{"uppercase rejected", "Weekly", reports.ErrInvalidName},
		{"space rejected", "weekly review", reports.ErrInvalidName},
		{"underscore rejected", "weekly_review", reports.ErrInvalidName},
		{"leading hyphen rejected", "-weekly", reports.ErrInvalidName},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()

			err := reports.ValidateName(c.input)

			if c.wantErr == nil && err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if c.wantErr != nil && !errors.Is(err, c.wantErr) {
				t.Fatalf("got %v, want errors.Is(%v)", err, c.wantErr)
			}
		})
	}
}

func TestValidateMetric(t *testing.T) {
	t.Parallel()

	for _, ok := range []string{"time", "amount"} {
		if err := reports.ValidateMetric(ok); err != nil {
			t.Errorf("expected %q valid, got %v", ok, err)
		}
	}

	for _, bad := range []string{"", "Time", "amounts", "hours"} {
		if err := reports.ValidateMetric(bad); !errors.Is(err, reports.ErrInvalidMetric) {
			t.Errorf("expected %q rejected, got %v", bad, err)
		}
	}
}

func TestValidateStyle(t *testing.T) {
	t.Parallel()

	for _, ok := range []string{"total", "average"} {
		if err := reports.ValidateStyle(ok); err != nil {
			t.Errorf("expected %q valid, got %v", ok, err)
		}
	}

	for _, bad := range []string{"", "Total", "avg", "mean"} {
		if err := reports.ValidateStyle(bad); !errors.Is(err, reports.ErrInvalidStyle) {
			t.Errorf("expected %q rejected, got %v", bad, err)
		}
	}
}

func TestValidatePeriod(t *testing.T) {
	t.Parallel()

	for _, ok := range []string{"day", "week", "month", "year"} {
		if err := reports.ValidatePeriod(ok); err != nil {
			t.Errorf("expected %q valid, got %v", ok, err)
		}
	}

	for _, bad := range []string{"", "days", "month-to-date", "decade"} {
		if err := reports.ValidatePeriod(bad); !errors.Is(err, reports.ErrInvalidPeriod) {
			t.Errorf("expected %q rejected, got %v", bad, err)
		}
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

```bash
go test ./internal/reports/...
```

Expected: build fails — `package internal/reports does not exist` or `undefined: reports.ValidateName`.

- [ ] **Step 3: Write the validators**

Create `internal/reports/validate.go`:

```go
// Package reports owns report definitions and their execution.
package reports

import (
	"errors"
	"fmt"
	"regexp"
)

// ErrInvalidName is returned when a report name doesn't match the allowed pattern.
var ErrInvalidName = errors.New("invalid report name")

// ErrInvalidMetric is returned when a metric is not "time" or "amount".
var ErrInvalidMetric = errors.New("invalid metric")

// ErrInvalidStyle is returned when a style is not "total" or "average".
var ErrInvalidStyle = errors.New("invalid style")

// ErrInvalidPeriod is returned when a period is not one of day/week/month/year.
var ErrInvalidPeriod = errors.New("invalid period")

// NameRegex is the regex enforced both client-side and at the DB CHECK level.
var NameRegex = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`) //nolint:gochecknoglobals // compiled once

// ValidateName returns nil if name is filename-safe and matches the DB CHECK.
func ValidateName(name string) error {
	if !NameRegex.MatchString(name) {
		return fmt.Errorf("%w: %q", ErrInvalidName, name)
	}

	return nil
}

// ValidateMetric returns nil if metric is "time" or "amount".
func ValidateMetric(metric string) error {
	switch metric {
	case "time", "amount":
		return nil
	}

	return fmt.Errorf("%w: %q", ErrInvalidMetric, metric)
}

// ValidateStyle returns nil if style is "total" or "average".
func ValidateStyle(style string) error {
	switch style {
	case "total", "average":
		return nil
	}

	return fmt.Errorf("%w: %q", ErrInvalidStyle, style)
}

// ValidatePeriod returns nil if period is one of "day", "week", "month", "year".
func ValidatePeriod(period string) error {
	switch period {
	case "day", "week", "month", "year":
		return nil
	}

	return fmt.Errorf("%w: %q", ErrInvalidPeriod, period)
}
```

- [ ] **Step 4: Run test to verify it passes**

```bash
go test ./internal/reports/...
```

Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/reports/validate.go internal/reports/validate_test.go
git commit -m "add report validators for name, metric, style, period"
```

---

## Task 3: Report types and CRUD against the DB

**Files:**
- Create: `internal/reports/report.go`

No tests in this task — the codebase does not unit-test SQL CRUD (see `internal/tickets/ticket.go`, untested). Manual verification happens in Task 10.

- [ ] **Step 1: Write the file**

Create `internal/reports/report.go`:

```go
package reports

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"git.sr.ht/~mr_mattr/slowmonster/internal/database"
)

// ErrNotFound is returned when a report cannot be found for the given user/name.
var ErrNotFound = errors.New("report not found")

// Report is a named collection of entries owned by one user.
type Report struct {
	CreatedAt time.Time `db:"created_at"`
	UpdatedAt time.Time `db:"updated_at"`
	Name      string    `db:"name"`
	Entries   []Entry
	ID        uuid.UUID `db:"id"`
	UserID    uuid.UUID `db:"user_id"`
}

// Entry is one row in a report: ticket × metric × style × period × goal.
type Entry struct {
	CreatedAt time.Time `db:"created_at"`
	UpdatedAt time.Time `db:"updated_at"`
	Metric    string    `db:"metric"`
	Style     string    `db:"style"`
	Period    string    `db:"period"`
	ID        uuid.UUID `db:"id"`
	ReportID  uuid.UUID `db:"report_id"`
	TicketID  uuid.UUID `db:"ticket_id"`
	Order     float64   `db:"order"`
	Goal      float64   `db:"goal"`
}

// Create inserts a report and its entries inside a single transaction.
// The caller must have validated name, metric, style, period before calling.
func Create(ctx context.Context, userID uuid.UUID, name string, entries []Entry) (*Report, error) {
	if len(entries) == 0 {
		return nil, fmt.Errorf("report must have at least one entry")
	}

	tx, err := database.Pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin tx: %w", err)
	}

	defer func() { _ = tx.Rollback(ctx) }()

	reportID := uuid.Must(uuid.NewV7())

	row := tx.QueryRow(ctx,
		`INSERT INTO reports (id, user_id, name) VALUES (@id, @user_id, @name)
		RETURNING id, user_id, name, created_at, updated_at`,
		pgx.NamedArgs{"id": reportID, "user_id": userID, "name": name})

	var r Report
	if err := row.Scan(&r.ID, &r.UserID, &r.Name, &r.CreatedAt, &r.UpdatedAt); err != nil {
		return nil, fmt.Errorf("inserting report: %w", err)
	}

	r.Entries = make([]Entry, 0, len(entries))

	for i, e := range entries {
		entryID := uuid.Must(uuid.NewV7())

		entryRow := tx.QueryRow(ctx,
			`INSERT INTO report_entries (id, report_id, ticket_id, "order", metric, style, period, goal)
			VALUES (@id, @report_id, @ticket_id, @order, @metric, @style, @period, @goal)
			RETURNING id, report_id, ticket_id, "order", metric, style, period, goal, created_at, updated_at`,
			pgx.NamedArgs{
				"id":        entryID,
				"report_id": reportID,
				"ticket_id": e.TicketID,
				"order":     float64(i),
				"metric":    e.Metric,
				"style":     e.Style,
				"period":    e.Period,
				"goal":      e.Goal,
			})

		var inserted Entry
		if err := entryRow.Scan(&inserted.ID, &inserted.ReportID, &inserted.TicketID, &inserted.Order,
			&inserted.Metric, &inserted.Style, &inserted.Period, &inserted.Goal,
			&inserted.CreatedAt, &inserted.UpdatedAt); err != nil {
			return nil, fmt.Errorf("inserting entry %d: %w", i, err)
		}

		r.Entries = append(r.Entries, inserted)
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit: %w", err)
	}

	return &r, nil
}

// List returns all reports for a user, alphabetically by name, with entries
// loaded and sorted by order.
func List(ctx context.Context, userID uuid.UUID) ([]Report, error) {
	rows, err := database.Pool.Query(ctx,
		`SELECT id, user_id, name, created_at, updated_at
		FROM reports WHERE user_id = @user_id ORDER BY name`,
		pgx.NamedArgs{"user_id": userID})
	if err != nil {
		return nil, fmt.Errorf("listing reports: %w", err)
	}

	reports, err := pgx.CollectRows(rows, pgx.RowToStructByName[Report])
	if err != nil {
		return nil, fmt.Errorf("collecting reports: %w", err)
	}

	for i := range reports {
		entries, err := entriesForReport(ctx, reports[i].ID)
		if err != nil {
			return nil, err
		}

		reports[i].Entries = entries
	}

	return reports, nil
}

func entriesForReport(ctx context.Context, reportID uuid.UUID) ([]Entry, error) {
	rows, err := database.Pool.Query(ctx,
		`SELECT id, report_id, ticket_id, "order", metric, style, period, goal, created_at, updated_at
		FROM report_entries WHERE report_id = @report_id ORDER BY "order"`,
		pgx.NamedArgs{"report_id": reportID})
	if err != nil {
		return nil, fmt.Errorf("listing entries: %w", err)
	}

	entries, err := pgx.CollectRows(rows, pgx.RowToStructByName[Entry])
	if err != nil {
		return nil, fmt.Errorf("collecting entries: %w", err)
	}

	return entries, nil
}

// Delete removes a report by name for the given user. Cascade drops entries.
// Returns ErrNotFound if no row matched.
func Delete(ctx context.Context, userID uuid.UUID, name string) error {
	cmd, err := database.Pool.Exec(ctx,
		`DELETE FROM reports WHERE user_id = @user_id AND name = @name`,
		pgx.NamedArgs{"user_id": userID, "name": name})
	if err != nil {
		return fmt.Errorf("deleting report: %w", err)
	}

	if cmd.RowsAffected() == 0 {
		return fmt.Errorf("%w: %q", ErrNotFound, name)
	}

	return nil
}
```

- [ ] **Step 2: Verify it builds**

```bash
go build ./internal/reports/...
```

Expected: no output, exit 0.

- [ ] **Step 3: Commit**

```bash
git add internal/reports/report.go
git commit -m "add reports CRUD against the database"
```

---

## Task 4: Executor — `RunAll`, windows, and value derivation

**Files:**
- Create: `internal/reports/run.go`
- Create: `internal/reports/run_test.go`

The interesting logic — window length, day denominator, and value formula — is testable without a DB. The `RunAll` glue function is verified manually in Task 10.

- [ ] **Step 1: Write the failing test**

Create `internal/reports/run_test.go`:

```go
package reports_test

import (
	"testing"
	"time"

	"git.sr.ht/~mr_mattr/slowmonster/internal/reports"
)

func TestWindowFor(t *testing.T) {
	t.Parallel()

	cases := []struct {
		period   string
		wantDur  time.Duration
		wantDays int
	}{
		{"day", 24 * time.Hour, 1},
		{"week", 7 * 24 * time.Hour, 7},
		{"month", 30 * 24 * time.Hour, 30},
		{"year", 365 * 24 * time.Hour, 365},
	}

	for _, c := range cases {
		t.Run(c.period, func(t *testing.T) {
			t.Parallel()

			gotDur, gotDays := reports.WindowFor(c.period)
			if gotDur != c.wantDur {
				t.Errorf("dur: got %v want %v", gotDur, c.wantDur)
			}

			if gotDays != c.wantDays {
				t.Errorf("days: got %d want %d", gotDays, c.wantDays)
			}
		})
	}
}

func TestWindowForUnknownReturnsZero(t *testing.T) {
	t.Parallel()

	dur, days := reports.WindowFor("decade")
	if dur != 0 || days != 0 {
		t.Errorf("expected zero values, got %v %d", dur, days)
	}
}

func TestDeriveValue(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name   string
		style  string
		days   int
		raw    float64
		want   float64
	}{
		{"total passthrough", "total", 30, 87.5, 87.5},
		{"average div by 7", "average", 7, 14.0, 2.0},
		{"average div by 30", "average", 30, 60.0, 2.0},
		{"average zero raw", "average", 30, 0.0, 0.0},
		{"unknown style passthrough", "median", 7, 5.0, 5.0},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()

			got := reports.DeriveValue(c.style, c.days, c.raw)
			if got != c.want {
				t.Errorf("got %v, want %v", got, c.want)
			}
		})
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

```bash
go test ./internal/reports/...
```

Expected: build fails — `undefined: reports.WindowFor` and `undefined: reports.DeriveValue`.

- [ ] **Step 3: Implement run.go**

Create `internal/reports/run.go`:

```go
package reports

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"

	"git.sr.ht/~mr_mattr/slowmonster/internal/tickets"
)

// Executed is the result of running one report definition.
type Executed struct {
	GeneratedAt time.Time
	Name        string
	Entries     []ExecutedEntry
}

// ExecutedEntry is one entry's evaluated result, paired with its definition.
type ExecutedEntry struct {
	TicketDescription string
	Metric            string
	Style             string
	Period            string
	TicketID          uuid.UUID
	Goal              float64
	Value             float64
}

// WindowFor returns the rolling window duration and the integer day count
// (denominator for "average" style) for a given period. Unknown periods
// return (0, 0).
func WindowFor(period string) (time.Duration, int) {
	switch period {
	case "day":
		return 24 * time.Hour, 1
	case "week":
		return 7 * 24 * time.Hour, 7
	case "month":
		return 30 * 24 * time.Hour, 30
	case "year":
		return 365 * 24 * time.Hour, 365
	}

	return 0, 0
}

// DeriveValue converts a raw total to a per-entry value based on style.
// "average" divides by the day count; "total" (and anything else) is a passthrough.
func DeriveValue(style string, days int, raw float64) float64 {
	if style == "average" && days > 0 {
		return raw / float64(days)
	}

	return raw
}

// RunAll executes every report owned by userID at the current wall-clock
// time and returns one Executed per definition.
func RunAll(ctx context.Context, userID uuid.UUID) ([]Executed, error) {
	defs, err := List(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("loading reports: %w", err)
	}

	now := time.Now().UTC()

	out := make([]Executed, 0, len(defs))
	for i := range defs {
		ex, err := runOne(ctx, userID, &defs[i], now)
		if err != nil {
			return nil, fmt.Errorf("running %q: %w", defs[i].Name, err)
		}

		out = append(out, ex)
	}

	return out, nil
}

func runOne(ctx context.Context, userID uuid.UUID, def *Report, now time.Time) (Executed, error) {
	out := Executed{
		Name:        def.Name,
		GeneratedAt: now,
		Entries:     make([]ExecutedEntry, 0, len(def.Entries)),
	}

	for _, e := range def.Entries {
		ee, err := runEntry(ctx, userID, &e, now)
		if err != nil {
			return Executed{}, err
		}

		out.Entries = append(out.Entries, ee)
	}

	return out, nil
}

func runEntry(ctx context.Context, userID uuid.UUID, e *Entry, now time.Time) (ExecutedEntry, error) {
	dur, days := WindowFor(e.Period)
	start := now.Add(-dur)

	totals, err := tickets.GetTotals(ctx, userID, []uuid.UUID{e.TicketID}, start, now, "total")
	if err != nil {
		return ExecutedEntry{}, fmt.Errorf("getting totals: %w", err)
	}

	t, err := tickets.GetTicketByID(ctx, userID, e.TicketID)
	if err != nil {
		return ExecutedEntry{}, fmt.Errorf("getting ticket: %w", err)
	}

	var raw float64

	if len(totals) > 0 {
		switch e.Metric {
		case "time":
			raw = totals[0].TimeTotal
		case "amount":
			raw = totals[0].AmountTotal
		}
	}

	return ExecutedEntry{
		TicketID:          e.TicketID,
		TicketDescription: t.Description,
		Metric:            e.Metric,
		Style:             e.Style,
		Period:            e.Period,
		Goal:              e.Goal,
		Value:             DeriveValue(e.Style, days, raw),
	}, nil
}
```

- [ ] **Step 4: Run test to verify it passes**

```bash
go test ./internal/reports/...
```

Expected: PASS — `TestWindowFor`, `TestWindowForUnknownReturnsZero`, `TestDeriveValue`, plus the validators from Task 2.

- [ ] **Step 5: Commit**

```bash
git add internal/reports/run.go internal/reports/run_test.go
git commit -m "add reports executor with rolling-window calc and value derivation"
```

---

## Task 5: Replace proto, regenerate, drop old API/CLI/client surface

This is the destructive transition. Several files break in the middle, so the whole task is one commit. Each step is small and the final compile check confirms it works.

**Files:**
- Replace: `api/report.proto`
- Regenerate: `api/report.pb.go`, `api/report_grpc.pb.go`
- Delete: `api/report_handler.go`
- Delete: `api/report_handler_test.go`
- Replace: `slowmo/client/reports.go`
- Replace: `slowmo/cmd/report.go` (stub for now; full implementation in Task 9)
- Delete: `slowmo/reports/ticket_totals.go`
- Delete: `slowmo/reports/ticket_totals_test.go`

- [ ] **Step 1: Replace `api/report.proto`**

Overwrite `api/report.proto` with:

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
  string metric = 3;
  string style = 4;
  string period = 5;
  double goal = 6;
}

message ExecutedReports {
  repeated ExecutedReport reports = 1;
}

message ExecutedReport {
  string name = 1;
  int64 generated_at = 2;
  repeated ExecutedEntry entries = 3;
}

message ExecutedEntry {
  string ticket_id = 1;
  string ticket_description = 2;
  string metric = 3;
  string style = 4;
  string period = 5;
  double goal = 6;
  double value = 7;
}
```

- [ ] **Step 2: Regenerate gRPC stubs**

```bash
just generate
```

Expected: protoc rewrites `api/report.pb.go` and `api/report_grpc.pb.go`. No errors.

- [ ] **Step 3: Delete old API handler and its test**

```bash
rm api/report_handler.go api/report_handler_test.go
```

- [ ] **Step 4: Replace the client wrapper with a minimal stub**

Overwrite `slowmo/client/reports.go`:

```go
// Package client provides gRPC client functionality for communicating with the slowmonster API.
package client
```

(Methods are added in Task 7.)

- [ ] **Step 5: Delete the old slowmo/reports package**

```bash
rm slowmo/reports/ticket_totals.go slowmo/reports/ticket_totals_test.go
```

- [ ] **Step 6: Replace `slowmo/cmd/report.go` with a stub**

Overwrite `slowmo/cmd/report.go`:

```go
package cmd

import "github.com/spf13/cobra"

func newReportCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "report",
		Short: "manage report definitions",
	}
}
```

(Subcommands are added in Task 9.)

- [ ] **Step 7: Verify the project builds**

```bash
go build ./...
```

Expected: no errors. The `Server` type in `api/server.go` still embeds `UnimplementedReportServServer`; with `report_handler.go` deleted, all four new RPCs return `Unimplemented`. The CLI builds with the stub.

- [ ] **Step 8: Run the test suite**

```bash
just test
```

Expected: all tests pass. The deleted `slowmo/reports/ticket_totals_test.go` and `api/report_handler_test.go` are gone, so nothing is exercising the old surface anymore.

- [ ] **Step 9: Commit**

```bash
git add -A api/report.proto api/report.pb.go api/report_grpc.pb.go \
            api/report_handler.go api/report_handler_test.go \
            slowmo/client/reports.go \
            slowmo/cmd/report.go \
            slowmo/reports/ticket_totals.go slowmo/reports/ticket_totals_test.go
git commit -m "replace report proto with CRUD + RunReports; drop old surfaces"
```

---

## Task 6: New API handler + conversions

**Files:**
- Create: `api/report_handler.go`
- Create: `api/report_handler_test.go`

The codebase tests handler logic only via pure conversion functions (see `api/ticket_handler_test.go::TestAToTicket`). We follow that pattern: write conversion-function tests; the RPC methods themselves are exercised manually in Task 10.

- [ ] **Step 1: Write the failing test**

Create `api/report_handler_test.go`:

```go
package api //nolint:testpackage // tests need access to unexported conversion functions

import (
	"testing"

	"github.com/google/uuid"

	"git.sr.ht/~mr_mattr/slowmonster/internal/reports"
)

func TestProtoEntryToInternal(t *testing.T) {
	t.Parallel()

	ticketID := uuid.MustParse("00000000-0000-0000-0000-000000000001")

	in := &ReportEntry{
		TicketId: ticketID.String(),
		Metric:   "time",
		Style:    "total",
		Period:   "month",
		Goal:     100.5,
	}

	got, err := protoEntryToInternal(in)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	want := reports.Entry{
		TicketID: ticketID,
		Metric:   "time",
		Style:    "total",
		Period:   "month",
		Goal:     100.5,
	}

	if got.TicketID != want.TicketID || got.Metric != want.Metric || got.Style != want.Style ||
		got.Period != want.Period || got.Goal != want.Goal {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestProtoEntryToInternalRejectsBadUUID(t *testing.T) {
	t.Parallel()

	_, err := protoEntryToInternal(&ReportEntry{TicketId: "not-a-uuid"})
	if err == nil {
		t.Fatal("expected error for bad UUID")
	}
}

func TestProtoEntryToInternalRejectsBadMetric(t *testing.T) {
	t.Parallel()

	_, err := protoEntryToInternal(&ReportEntry{
		TicketId: "00000000-0000-0000-0000-000000000001",
		Metric:   "hours",
		Style:    "total",
		Period:   "month",
	})
	if err == nil {
		t.Fatal("expected error for bad metric")
	}
}

func TestExecutedToProto(t *testing.T) {
	t.Parallel()

	ticketID := uuid.MustParse("00000000-0000-0000-0000-000000000002")

	in := &reports.Executed{
		Name: "weekly",
		Entries: []reports.ExecutedEntry{
			{
				TicketID:          ticketID,
				TicketDescription: "Tckt-1",
				Metric:            "amount",
				Style:             "average",
				Period:             "week",
				Goal:              20,
				Value:             12.5,
			},
		},
	}

	got := executedToProto(in)

	if got.GetName() != "weekly" {
		t.Errorf("name: got %q want %q", got.GetName(), "weekly")
	}

	if len(got.GetEntries()) != 1 {
		t.Fatalf("entries: got %d want 1", len(got.GetEntries()))
	}

	e := got.GetEntries()[0]
	if e.GetTicketId() != ticketID.String() {
		t.Errorf("ticket id: got %q want %q", e.GetTicketId(), ticketID.String())
	}

	if e.GetTicketDescription() != "Tckt-1" {
		t.Errorf("description mismatch")
	}

	if e.GetValue() != 12.5 {
		t.Errorf("value: got %v want 12.5", e.GetValue())
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

```bash
go test ./api/...
```

Expected: build fails — `undefined: protoEntryToInternal`, `undefined: executedToProto`.

- [ ] **Step 3: Write the handler**

Create `api/report_handler.go`:

```go
package api

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"git.sr.ht/~mr_mattr/slowmonster/internal/reports"
)

// CreateReport stores a new report definition for the calling user.
func (s *Server) CreateReport(ctx context.Context, req *CreateReportRequest) (*Report, error) {
	userID, err := getUserIDFromContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("getting user ID: %w", err)
	}

	if err := reports.ValidateName(req.GetName()); err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "%v", err)
	}

	if len(req.GetEntries()) == 0 {
		return nil, status.Error(codes.InvalidArgument, "report must have at least one entry")
	}

	entries := make([]reports.Entry, 0, len(req.GetEntries()))
	for _, pe := range req.GetEntries() {
		ie, errConv := protoEntryToInternal(pe)
		if errConv != nil {
			return nil, status.Errorf(codes.InvalidArgument, "%v", errConv)
		}

		entries = append(entries, ie)
	}

	rep, err := reports.Create(ctx, userID, req.GetName(), entries)
	if err != nil {
		return nil, fmt.Errorf("creating report: %w", err)
	}

	return reportToProto(rep), nil
}

// ListReports returns all of the calling user's reports.
func (s *Server) ListReports(ctx context.Context, _ *ListReportsRequest) (*Reports, error) {
	userID, err := getUserIDFromContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("getting user ID: %w", err)
	}

	reps, err := reports.List(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("listing reports: %w", err)
	}

	out := make([]*Report, 0, len(reps))
	for i := range reps {
		out = append(out, reportToProto(&reps[i]))
	}

	return &Reports{Reports: out}, nil
}

// DeleteReport removes a report by name for the calling user.
func (s *Server) DeleteReport(ctx context.Context, req *DeleteReportRequest) (*DeleteReportResponse, error) {
	userID, err := getUserIDFromContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("getting user ID: %w", err)
	}

	if err := reports.Delete(ctx, userID, req.GetName()); err != nil {
		if errors.Is(err, reports.ErrNotFound) {
			return nil, status.Errorf(codes.NotFound, "%v", err)
		}

		return nil, fmt.Errorf("deleting report: %w", err)
	}

	return &DeleteReportResponse{}, nil
}

// RunReports executes all of the calling user's reports and returns the results.
func (s *Server) RunReports(ctx context.Context, _ *RunReportsRequest) (*ExecutedReports, error) {
	userID, err := getUserIDFromContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("getting user ID: %w", err)
	}

	executed, err := reports.RunAll(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("running reports: %w", err)
	}

	out := make([]*ExecutedReport, 0, len(executed))
	for i := range executed {
		out = append(out, executedToProto(&executed[i]))
	}

	return &ExecutedReports{Reports: out}, nil
}

func protoEntryToInternal(p *ReportEntry) (reports.Entry, error) {
	ticketID, err := uuid.Parse(p.GetTicketId())
	if err != nil {
		return reports.Entry{}, fmt.Errorf("parsing ticket id: %w", err)
	}

	if err := reports.ValidateMetric(p.GetMetric()); err != nil {
		return reports.Entry{}, err
	}

	if err := reports.ValidateStyle(p.GetStyle()); err != nil {
		return reports.Entry{}, err
	}

	if err := reports.ValidatePeriod(p.GetPeriod()); err != nil {
		return reports.Entry{}, err
	}

	return reports.Entry{
		TicketID: ticketID,
		Metric:   p.GetMetric(),
		Style:    p.GetStyle(),
		Period:   p.GetPeriod(),
		Goal:     p.GetGoal(),
	}, nil
}

func reportToProto(r *reports.Report) *Report {
	out := &Report{
		Id:      r.ID.String(),
		Name:    r.Name,
		Entries: make([]*ReportEntry, 0, len(r.Entries)),
	}

	for _, e := range r.Entries {
		out.Entries = append(out.Entries, &ReportEntry{
			Id:       e.ID.String(),
			TicketId: e.TicketID.String(),
			Metric:   e.Metric,
			Style:    e.Style,
			Period:   e.Period,
			Goal:     e.Goal,
		})
	}

	return out
}

func executedToProto(e *reports.Executed) *ExecutedReport {
	out := &ExecutedReport{
		Name:        e.Name,
		GeneratedAt: e.GeneratedAt.UnixNano(),
		Entries:     make([]*ExecutedEntry, 0, len(e.Entries)),
	}

	for _, en := range e.Entries {
		out.Entries = append(out.Entries, &ExecutedEntry{
			TicketId:          en.TicketID.String(),
			TicketDescription: en.TicketDescription,
			Metric:            en.Metric,
			Style:             en.Style,
			Period:            en.Period,
			Goal:              en.Goal,
			Value:             en.Value,
		})
	}

	return out
}
```

- [ ] **Step 4: Run test to verify it passes**

```bash
go test ./api/...
```

Expected: PASS for the new tests; existing api tests continue to pass.

- [ ] **Step 5: Commit**

```bash
git add api/report_handler.go api/report_handler_test.go
git commit -m "implement ReportServ RPCs delegating to internal/reports"
```

---

## Task 7: Client wrapper for the four RPCs

**Files:**
- Replace: `slowmo/client/reports.go`

- [ ] **Step 1: Write the file**

Overwrite `slowmo/client/reports.go`:

```go
package client

import (
	"context"
	"fmt"

	"git.sr.ht/~mr_mattr/slowmonster/api"
)

// ReportClient is the interface to the reports API.
type ReportClient interface {
	CreateReport(name string, entries []*api.ReportEntry) (*api.Report, error)
	ListReports() ([]*api.Report, error)
	DeleteReport(name string) error
	RunReports() ([]*api.ExecutedReport, error)
}

// CreateReport creates a new report definition.
func (s *Session) CreateReport(name string, entries []*api.ReportEntry) (*api.Report, error) {
	r, err := s.reports.CreateReport(context.Background(), &api.CreateReportRequest{
		Name:    name,
		Entries: entries,
	})
	if err != nil {
		return nil, fmt.Errorf("calling CreateReport: %w", err)
	}

	return r, nil
}

// ListReports returns all of the caller's reports.
func (s *Session) ListReports() ([]*api.Report, error) {
	resp, err := s.reports.ListReports(context.Background(), &api.ListReportsRequest{})
	if err != nil {
		return nil, fmt.Errorf("calling ListReports: %w", err)
	}

	return resp.GetReports(), nil
}

// DeleteReport deletes a report definition by name.
func (s *Session) DeleteReport(name string) error {
	if _, err := s.reports.DeleteReport(context.Background(), &api.DeleteReportRequest{Name: name}); err != nil {
		return fmt.Errorf("calling DeleteReport: %w", err)
	}

	return nil
}

// RunReports executes all of the caller's reports and returns the results.
func (s *Session) RunReports() ([]*api.ExecutedReport, error) {
	resp, err := s.reports.RunReports(context.Background(), &api.RunReportsRequest{})
	if err != nil {
		return nil, fmt.Errorf("calling RunReports: %w", err)
	}

	return resp.GetReports(), nil
}
```

- [ ] **Step 2: Verify it builds**

```bash
go build ./...
```

Expected: no errors.

- [ ] **Step 3: Commit**

```bash
git add slowmo/client/reports.go
git commit -m "add slowmo client methods for the new ReportServ"
```

---

## Task 8: Markdown renderer

**Files:**
- Create: `slowmo/reports/markdown.go`
- Create: `slowmo/reports/markdown_test.go`

The slowmo/reports package was emptied in Task 5; we re-establish it here with the renderer.

- [ ] **Step 1: Write the failing test**

Create `slowmo/reports/markdown_test.go`:

```go
package reports_test

import (
	"strings"
	"testing"
	"time"

	"git.sr.ht/~mr_mattr/slowmonster/api"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/reports"
)

func TestRenderMarkdownAllCombinations(t *testing.T) {
	t.Parallel()

	generated := time.Date(2026, 4, 28, 14, 30, 0, 0, time.UTC)

	exec := &api.ExecutedReport{
		Name:        "weekly-review",
		GeneratedAt: generated.UnixNano(),
		Entries: []*api.ExecutedEntry{
			{
				TicketId:          "00000000-0000-0000-0000-0000a1b2c3d4",
				TicketDescription: "Tckt-1",
				Metric:            "time",
				Style:             "total",
				Period:            "month",
				Goal:              100,
				Value:             87.5,
			},
			{
				TicketId:          "00000000-0000-0000-0000-0000e5f6a7b8",
				TicketDescription: "Tckt-2",
				Metric:            "time",
				Style:             "average",
				Period:            "week",
				Goal:              3,
				Value:             2.25,
			},
			{
				TicketId:          "00000000-0000-0000-0000-0000c9d0e1f2",
				TicketDescription: "Tckt-3",
				Metric:            "amount",
				Style:             "total",
				Period:            "year",
				Goal:              1000,
				Value:             425.5,
			},
			{
				TicketId:          "00000000-0000-0000-0000-00003344aabb",
				TicketDescription: "Tckt-4",
				Metric:            "amount",
				Style:             "average",
				Period:            "week",
				Goal:              20,
				Value:             12.5,
			},
		},
	}

	got := string(reports.RenderMarkdown(exec, time.UTC))

	wantSubstrings := []string{
		"# weekly-review",
		"_Generated 2026-04-28T14:30:00Z_",
		"| Ticket",
		"Tckt-1 (a1b2c3d4)",
		"| time | total | month | 87:30 | 100:00 | -12:30 |",
		"Tckt-2 (e5f6a7b8)",
		"| time | average | week | 2:15/day | 3:00 | -0:45/day |",
		"Tckt-3 (c9d0e1f2)",
		"| amount | total | year | 425.50 | 1000.00 | -574.50 |",
		"Tckt-4 (3344aabb)",
		"| amount | average | week | 12.50/day | 20.00 | -7.50/day |",
	}

	for _, want := range wantSubstrings {
		if !strings.Contains(got, want) {
			t.Errorf("output missing %q\nfull output:\n%s", want, got)
		}
	}
}

func TestRenderMarkdownEscapesPipes(t *testing.T) {
	t.Parallel()

	exec := &api.ExecutedReport{
		Name:        "r",
		GeneratedAt: time.Date(2026, 4, 28, 0, 0, 0, 0, time.UTC).UnixNano(),
		Entries: []*api.ExecutedEntry{
			{
				TicketId:          "00000000-0000-0000-0000-000011111111",
				TicketDescription: "build a|b",
				Metric:            "time",
				Style:             "total",
				Period:            "day",
				Goal:              1,
				Value:             0,
			},
		},
	}

	got := string(reports.RenderMarkdown(exec, time.UTC))

	if !strings.Contains(got, `build a\|b (11111111)`) {
		t.Errorf("expected escaped pipe in output:\n%s", got)
	}
}

func TestRenderMarkdownPositiveDelta(t *testing.T) {
	t.Parallel()

	exec := &api.ExecutedReport{
		Name:        "r",
		GeneratedAt: time.Date(2026, 4, 28, 0, 0, 0, 0, time.UTC).UnixNano(),
		Entries: []*api.ExecutedEntry{
			{
				TicketId:          "00000000-0000-0000-0000-000022222222",
				TicketDescription: "Tckt",
				Metric:            "amount",
				Style:             "total",
				Period:            "day",
				Goal:              10,
				Value:             15,
			},
		},
	}

	got := string(reports.RenderMarkdown(exec, time.UTC))

	if !strings.Contains(got, "| 15.00 | 10.00 | 5.00 |") {
		t.Errorf("expected unsigned positive delta:\n%s", got)
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

```bash
go test ./slowmo/reports/...
```

Expected: build fails — `undefined: reports.RenderMarkdown`.

- [ ] **Step 3: Write the renderer**

Create `slowmo/reports/markdown.go`:

```go
// Package reports renders report data for the slowmo CLI.
package reports

import (
	"bytes"
	"fmt"
	"strings"
	"time"

	"git.sr.ht/~mr_mattr/slowmonster/api"
)

const (
	shortIDLen     = 8
	minutesPerHour = 60
)

// RenderMarkdown converts an ExecutedReport into a Markdown document.
func RenderMarkdown(r *api.ExecutedReport, loc *time.Location) []byte {
	var b bytes.Buffer

	fmt.Fprintf(&b, "# %s\n\n", r.GetName())

	generated := time.Unix(0, r.GetGeneratedAt()).In(loc)
	fmt.Fprintf(&b, "_Generated %s_\n\n", generated.Format(time.RFC3339))

	fmt.Fprintln(&b, "| Ticket | Metric | Style | Period | Value | Goal | Δ |")
	fmt.Fprintln(&b, "|--------|--------|-------|--------|-------|------|---|")

	for _, e := range r.GetEntries() {
		fmt.Fprintf(&b, "| %s | %s | %s | %s | %s | %s | %s |\n",
			ticketCell(e),
			e.GetMetric(),
			e.GetStyle(),
			e.GetPeriod(),
			valueCell(e),
			goalCell(e),
			deltaCell(e),
		)
	}

	return b.Bytes()
}

func ticketCell(e *api.ExecutedEntry) string {
	desc := strings.ReplaceAll(e.GetTicketDescription(), "|", `\|`)

	return fmt.Sprintf("%s (%s)", desc, shortID(e.GetTicketId()))
}

func shortID(full string) string {
	if len(full) < shortIDLen {
		return full
	}

	return full[len(full)-shortIDLen:]
}

func valueCell(e *api.ExecutedEntry) string {
	switch {
	case e.GetMetric() == "time" && e.GetStyle() == "total":
		return formatHoursMinutes(e.GetValue())
	case e.GetMetric() == "time" && e.GetStyle() == "average":
		return formatHoursMinutes(e.GetValue()) + "/day"
	case e.GetMetric() == "amount" && e.GetStyle() == "total":
		return fmt.Sprintf("%.2f", e.GetValue())
	case e.GetMetric() == "amount" && e.GetStyle() == "average":
		return fmt.Sprintf("%.2f/day", e.GetValue())
	}

	return ""
}

func goalCell(e *api.ExecutedEntry) string {
	if e.GetMetric() == "time" {
		return formatHoursMinutes(e.GetGoal())
	}

	return fmt.Sprintf("%.2f", e.GetGoal())
}

func deltaCell(e *api.ExecutedEntry) string {
	delta := e.GetValue() - e.GetGoal()

	sign := ""
	if delta < 0 {
		sign = "-"
		delta = -delta
	}

	switch {
	case e.GetMetric() == "time" && e.GetStyle() == "total":
		return sign + formatHoursMinutes(delta)
	case e.GetMetric() == "time" && e.GetStyle() == "average":
		return sign + formatHoursMinutes(delta) + "/day"
	case e.GetMetric() == "amount" && e.GetStyle() == "total":
		return fmt.Sprintf("%s%.2f", sign, delta)
	case e.GetMetric() == "amount" && e.GetStyle() == "average":
		return fmt.Sprintf("%s%.2f/day", sign, delta)
	}

	return ""
}

func formatHoursMinutes(hours float64) string {
	h := int(hours)
	m := int((hours - float64(h)) * minutesPerHour)

	return fmt.Sprintf("%d:%02d", h, m)
}
```

- [ ] **Step 4: Run test to verify it passes**

```bash
go test ./slowmo/reports/...
```

Expected: PASS for all three tests.

- [ ] **Step 5: Commit**

```bash
git add slowmo/reports/markdown.go slowmo/reports/markdown_test.go
git commit -m "render executed reports to markdown"
```

---

## Task 9: CLI subcommands and prompt flow

**Files:**
- Modify: `slowmo/testhelper/interactor.go` (add read/select queues)
- Replace: `slowmo/cmd/report.go`
- Create: `slowmo/cmd/report_test.go`

- [ ] **Step 1: Add queue support to the testhelper**

Modify `slowmo/testhelper/interactor.go`. Add new fields to the `Returner` struct and helpers, and update `Read` and `Select` to consume queues when set.

Locate the struct definition and add `readQueue` / `selectQueue` fields:

```go
// Returner implements interactor and allows a test to determine the inputs and outputs of an edit.
type Returner struct {
	readStr     string
	readPwd     string
	selectStr   string
	selectErr   error
	printOut    *bytes.Buffer
	loc         *time.Location
	editIn      []byte
	editOut     []byte
	editQueue   [][]byte
	readQueue   []string
	selectQueue []selectStep
}

type selectStep struct {
	value string
	err   error
}
```

Add the queue setters above `Wait`:

```go
// SetReadQueue sets a queue of strings returned in order by successive Read calls.
// Once exhausted, falls back to the value set by SetReads.
func (r *Returner) SetReadQueue(values ...string) {
	r.readQueue = append([]string(nil), values...)
}

// SetSelectQueue sets a queue of (value, err) pairs returned in order by successive Select calls.
// Once exhausted, falls back to the values set by SetSelect.
func (r *Returner) SetSelectQueue(values ...string) {
	steps := make([]selectStep, len(values))
	for i, v := range values {
		steps[i] = selectStep{value: v}
	}

	r.selectQueue = steps
}
```

Update `Read` to consume the queue:

```go
// Read returns the stored readStr.
func (r *Returner) Read() (string, error) {
	if len(r.readQueue) > 0 {
		v := r.readQueue[0]
		r.readQueue = r.readQueue[1:]

		return v, nil
	}

	return r.readStr, nil
}
```

Update `Select` to consume the queue:

```go
// Select returns the stored selectStr and selectErr.
func (r *Returner) Select(_ []string) (string, error) {
	if len(r.selectQueue) > 0 {
		s := r.selectQueue[0]
		r.selectQueue = r.selectQueue[1:]

		return s.value, s.err
	}

	return r.selectStr, r.selectErr
}
```

- [ ] **Step 2: Run existing tests to verify nothing regressed**

```bash
go test ./slowmo/...
```

Expected: PASS — existing tests don't use the queues, fall through to the legacy path.

- [ ] **Step 3: Write the failing CLI test**

Create `slowmo/cmd/report_test.go`:

```go
package cmd //nolint:testpackage // tests need access to unexported helpers

import (
	"errors"
	"strings"
	"testing"

	"git.sr.ht/~mr_mattr/slowmonster/api"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/client"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/testhelper"
)

type fakeReportAndTicketClient struct {
	tickets       []*api.Ticket
	createCall    *createCall
	listResponse  []*api.Report
	listErr       error
	deleted       string
	deleteErr     error
	createReturns *api.Report
	createErr     error
}

type createCall struct {
	name    string
	entries []*api.ReportEntry
}

func (f *fakeReportAndTicketClient) GetTickets() ([]*api.Ticket, error) {
	return f.tickets, nil
}

func (f *fakeReportAndTicketClient) CreateTicket(*api.Ticket) error                       { return nil }
func (f *fakeReportAndTicketClient) UpdateTicket(*api.Ticket) error                       { return nil }
func (f *fakeReportAndTicketClient) DeleteTicket(*api.Ticket) error                       { return nil }
func (f *fakeReportAndTicketClient) ReorderTickets([]client.TicketOrder, []string) error { return nil }

func (f *fakeReportAndTicketClient) CreateReport(name string, entries []*api.ReportEntry) (*api.Report, error) {
	f.createCall = &createCall{name: name, entries: entries}

	return f.createReturns, f.createErr
}

func (f *fakeReportAndTicketClient) ListReports() ([]*api.Report, error) {
	return f.listResponse, f.listErr
}

func (f *fakeReportAndTicketClient) DeleteReport(name string) error {
	f.deleted = name

	return f.deleteErr
}

func (f *fakeReportAndTicketClient) RunReports() ([]*api.ExecutedReport, error) {
	return nil, nil
}

func TestRunCreateReportHappyPath(t *testing.T) {
	t.Parallel()

	ticketID := "00000000-0000-0000-0000-000011111111"

	client := &fakeReportAndTicketClient{
		tickets: []*api.Ticket{
			{Id: ticketID, Description: "Test ticket"},
		},
		createReturns: &api.Report{Name: "weekly", Entries: []*api.ReportEntry{{}}},
	}

	u := testhelper.NewReturner()
	// Sequence: name, metric, style, period, goal, "n" (no more entries), "y" (confirm save)
	u.SetReadQueue("weekly", "t", "t", "m", "100", "n", "y")
	u.SetSelect(ticketID+" - Test ticket", nil)

	if err := runCreateReport(client, u, client); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if client.createCall == nil {
		t.Fatal("CreateReport not called")
	}

	if client.createCall.name != "weekly" {
		t.Errorf("name: got %q want %q", client.createCall.name, "weekly")
	}

	if len(client.createCall.entries) != 1 {
		t.Fatalf("entries: got %d want 1", len(client.createCall.entries))
	}

	got := client.createCall.entries[0]
	if got.GetTicketId() != ticketID {
		t.Errorf("ticket id: got %q want %q", got.GetTicketId(), ticketID)
	}

	if got.GetMetric() != "time" || got.GetStyle() != "total" || got.GetPeriod() != "month" {
		t.Errorf("entry fields wrong: %+v", got)
	}

	if got.GetGoal() != 100 {
		t.Errorf("goal: got %v want 100", got.GetGoal())
	}
}

func TestRunCreateReportRejectsBadName(t *testing.T) {
	t.Parallel()

	ticketID := "00000000-0000-0000-0000-000011111111"

	client := &fakeReportAndTicketClient{
		tickets:       []*api.Ticket{{Id: ticketID, Description: "Test"}},
		createReturns: &api.Report{Name: "ok"},
	}

	u := testhelper.NewReturner()
	// "Bad Name" rejected (uppercase + space), then "ok-name" accepted.
	u.SetReadQueue("Bad Name", "ok-name", "t", "t", "d", "1", "n", "y")
	u.SetSelect(ticketID+" - Test", nil)

	if err := runCreateReport(client, u, client); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if client.createCall == nil || client.createCall.name != "ok-name" {
		t.Errorf("expected name 'ok-name', got call %+v", client.createCall)
	}

	if !strings.Contains(u.Output(), "name must match") {
		t.Errorf("expected validation message; output:\n%s", u.Output())
	}
}

func TestRunCreateReportRejectsBadGoal(t *testing.T) {
	t.Parallel()

	ticketID := "00000000-0000-0000-0000-000011111111"

	client := &fakeReportAndTicketClient{
		tickets:       []*api.Ticket{{Id: ticketID, Description: "Test"}},
		createReturns: &api.Report{Name: "n"},
	}

	u := testhelper.NewReturner()
	// goal: "abc" rejected, "1.5" accepted.
	u.SetReadQueue("n", "t", "t", "d", "abc", "1.5", "n", "y")
	u.SetSelect(ticketID+" - Test", nil)

	if err := runCreateReport(client, u, client); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if client.createCall.entries[0].GetGoal() != 1.5 {
		t.Errorf("goal: got %v want 1.5", client.createCall.entries[0].GetGoal())
	}

	if !strings.Contains(u.Output(), "invalid number") {
		t.Errorf("expected validation message; output:\n%s", u.Output())
	}
}

func TestRunListReports(t *testing.T) {
	t.Parallel()

	client := &fakeReportAndTicketClient{
		listResponse: []*api.Report{
			{Name: "weekly", Entries: []*api.ReportEntry{{}, {}, {}}},
			{Name: "quarterly", Entries: []*api.ReportEntry{{}, {}}},
		},
	}

	u := testhelper.NewReturner()

	if err := runListReports(client, u); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	out := u.Output()
	if !strings.Contains(out, "weekly  (3 entries)") || !strings.Contains(out, "quarterly  (2 entries)") {
		t.Errorf("unexpected list output:\n%s", out)
	}
}

func TestRunDeleteReportConfirms(t *testing.T) {
	t.Parallel()

	client := &fakeReportAndTicketClient{}

	u := testhelper.NewReturner()
	u.SetReadQueue("y")

	if err := runDeleteReport(client, u, "weekly"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if client.deleted != "weekly" {
		t.Errorf("deleted: got %q want %q", client.deleted, "weekly")
	}
}

func TestRunDeleteReportCancels(t *testing.T) {
	t.Parallel()

	client := &fakeReportAndTicketClient{}

	u := testhelper.NewReturner()
	u.SetReadQueue("n")

	if err := runDeleteReport(client, u, "weekly"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if client.deleted != "" {
		t.Errorf("expected no delete, got %q", client.deleted)
	}
}

func TestRunDeleteReportPropagatesError(t *testing.T) {
	t.Parallel()

	wantErr := errors.New("boom")
	client := &fakeReportAndTicketClient{deleteErr: wantErr}

	u := testhelper.NewReturner()
	u.SetReadQueue("y")

	err := runDeleteReport(client, u, "weekly")
	if !errors.Is(err, wantErr) {
		t.Errorf("got %v, want errors.Is(%v)", err, wantErr)
	}
}
```

- [ ] **Step 4: Run test to verify it fails**

```bash
go test ./slowmo/cmd/...
```

Expected: build fails — `undefined: runCreateReport`, etc.

- [ ] **Step 5: Replace `slowmo/cmd/report.go`**

Overwrite `slowmo/cmd/report.go`:

```go
package cmd

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"git.sr.ht/~mr_mattr/slowmonster/api"
	"git.sr.ht/~mr_mattr/slowmonster/internal/reports"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/client"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/picker"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/ui"
)

// reportTicketClient bundles the picker dependency with the reports surface.
type reportTicketClient interface {
	client.TicketClient
	client.ReportClient
}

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

func newReportCreateCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "create",
		Short: "create a new report definition",
		RunE: func(cmd *cobra.Command, _ []string) error {
			app := appFromCmd(cmd)

			return runCreateReport(app.Client, app.UI, app.Client)
		},
	}
}

func newReportListCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "list report definitions",
		RunE: func(cmd *cobra.Command, _ []string) error {
			app := appFromCmd(cmd)

			return runListReports(app.Client, app.UI)
		},
	}
}

func newReportDeleteCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "delete <name>",
		Short: "delete a report definition",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			app := appFromCmd(cmd)

			return runDeleteReport(app.Client, app.UI, args[0])
		},
	}
}

func runCreateReport(tickets client.TicketClient, u ui.Interactor, rc client.ReportClient) error {
	name, err := promptReportName(u)
	if err != nil {
		if errors.Is(err, ui.ErrSelectionCanceled) {
			return nil
		}

		return err
	}

	var entries []*api.ReportEntry

	for {
		entry, errEntry := promptReportEntry(tickets, u)
		if errors.Is(errEntry, ui.ErrSelectionCanceled) {
			return nil
		}

		if errEntry != nil {
			return errEntry
		}

		entries = append(entries, entry)

		more, errMore := promptYesNo(u, "Add another entry? [y/N]: ", false)
		if errMore != nil {
			return errMore
		}

		if !more {
			break
		}
	}

	if len(entries) == 0 {
		u.Displayln("No entries; nothing to save.")

		return nil
	}

	confirm, err := promptYesNo(u, fmt.Sprintf("Save report %q with %d entries? [Y/n]: ", name, len(entries)), true)
	if err != nil {
		return err
	}

	if !confirm {
		u.Displayln("Canceled.")

		return nil
	}

	if _, err := rc.CreateReport(name, entries); err != nil {
		return fmt.Errorf("creating report: %w", err)
	}

	u.Displayf("Created %q with %d entries.\n", name, len(entries))

	return nil
}

func runListReports(rc client.ReportClient, u ui.Interactor) error {
	rs, err := rc.ListReports()
	if err != nil {
		return fmt.Errorf("listing reports: %w", err)
	}

	if len(rs) == 0 {
		u.Displayln("No reports defined.")

		return nil
	}

	for _, r := range rs {
		u.Displayf("%s  (%d entries)\n", r.GetName(), len(r.GetEntries()))
	}

	return nil
}

func runDeleteReport(rc client.ReportClient, u ui.Interactor, name string) error {
	confirm, err := promptYesNo(u, fmt.Sprintf("Delete report %q? [y/N]: ", name), false)
	if err != nil {
		return err
	}

	if !confirm {
		u.Displayln("Canceled.")

		return nil
	}

	if err := rc.DeleteReport(name); err != nil {
		return fmt.Errorf("deleting report: %w", err)
	}

	u.Displayf("Deleted %q.\n", name)

	return nil
}

func promptReportName(u ui.Interactor) (string, error) {
	for {
		u.Display("Report name: ")

		s, err := u.Read()
		if err != nil {
			return "", fmt.Errorf("reading name: %w", err)
		}

		s = strings.TrimSpace(s)

		if errVal := reports.ValidateName(s); errVal != nil {
			u.Displayln("name must match [a-z0-9][a-z0-9-]*")

			continue
		}

		return s, nil
	}
}

func promptReportEntry(tickets client.TicketClient, u ui.Interactor) (*api.ReportEntry, error) {
	ticketID, err := pickTicketWithClient(tickets, u)
	if err != nil {
		return nil, err
	}

	metric, err := promptChoice(u, "Metric: [t]ime / [a]mount: ", map[string]string{"t": "time", "a": "amount"})
	if err != nil {
		return nil, err
	}

	style, err := promptChoice(u, "Style: [t]otal / [a]verage: ", map[string]string{"t": "total", "a": "average"})
	if err != nil {
		return nil, err
	}

	period, err := promptChoice(u, "Period: [d]ay / [w]eek / [m]onth / [y]ear: ", map[string]string{"d": "day", "w": "week", "m": "month", "y": "year"})
	if err != nil {
		return nil, err
	}

	goal, err := promptFloat(u, "Goal: ")
	if err != nil {
		return nil, err
	}

	return &api.ReportEntry{
		TicketId: ticketID,
		Metric:   metric,
		Style:    style,
		Period:   period,
		Goal:     goal,
	}, nil
}

func pickTicketWithClient(tc client.TicketClient, u ui.Interactor) (string, error) {
	apiTickets, err := tc.GetTickets()
	if err != nil {
		return "", fmt.Errorf("failed to fetch tickets: %w", err)
	}

	items := make([]picker.Item, len(apiTickets))
	for i := range apiTickets {
		items[i] = picker.Item{
			ID:    apiTickets[i].GetId(),
			Label: fmt.Sprintf("%s - %s", apiTickets[i].GetId(), apiTickets[i].GetDescription()),
		}
	}

	id, err := picker.Pick(u, items, "open tickets")
	if err != nil {
		return "", fmt.Errorf("ticket selection failed: %w", err)
	}

	return id, nil
}

func promptChoice(u ui.Interactor, prompt string, choices map[string]string) (string, error) {
	for {
		u.Display(prompt)

		s, err := u.Read()
		if err != nil {
			return "", fmt.Errorf("reading choice: %w", err)
		}

		s = strings.ToLower(strings.TrimSpace(s))
		if v, ok := choices[s]; ok {
			return v, nil
		}

		u.Displayln("invalid choice")
	}
}

func promptFloat(u ui.Interactor, prompt string) (float64, error) {
	for {
		u.Display(prompt)

		s, err := u.Read()
		if err != nil {
			return 0, fmt.Errorf("reading number: %w", err)
		}

		v, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
		if err != nil {
			u.Displayln("invalid number")

			continue
		}

		return v, nil
	}
}

func promptYesNo(u ui.Interactor, prompt string, def bool) (bool, error) {
	u.Display(prompt)

	s, err := u.Read()
	if err != nil {
		return false, fmt.Errorf("reading yes/no: %w", err)
	}

	s = strings.ToLower(strings.TrimSpace(s))
	if s == "" {
		return def, nil
	}

	return s == "y" || s == "yes", nil
}
```

- [ ] **Step 6: Run test to verify it passes**

```bash
go test ./slowmo/cmd/...
```

Expected: PASS for all six new tests.

- [ ] **Step 7: Verify whole project builds and tests pass**

```bash
go build ./... && just test
```

Expected: all tests pass.

- [ ] **Step 8: Commit**

```bash
git add slowmo/testhelper/interactor.go slowmo/cmd/report.go slowmo/cmd/report_test.go
git commit -m "add interactive slowmo report create/list/delete subcommands"
```

---

## Task 10: Sync state and paths for reports

**Files:**
- Modify: `slowmo/sync/state.go`
- Modify: `slowmo/sync/paths.go`

- [ ] **Step 1: Extend `State`**

Modify `slowmo/sync/state.go`. Add `Reports` field to the struct, initialize it in `LoadState`, and add `SetReport` / `RemoveReport`.

Locate the `State` struct (line 19) and replace with:

```go
// State is the persistent sync state stored in .state.json.
type State struct {
	Tickets  map[string]TicketState `json:"tickets"`
	Reports  map[string]int64       `json:"reports,omitempty"`
	LastPull int64                  `json:"last_pull"`
}
```

In `LoadState`, after the existing nil-Tickets guard (around line 47), add:

```go
	if s.Reports == nil {
		s.Reports = make(map[string]int64)
	}
```

Also update the empty-state return at line 35:

```go
		if errors.Is(err, fs.ErrNotExist) {
			return &State{
				Tickets: make(map[string]TicketState),
				Reports: make(map[string]int64),
			}, nil
		}
```

Add new methods at the bottom of the file:

```go
// SetReport records that the report file with this name was just written.
func (s *State) SetReport(name string, writtenAt int64) {
	if s.Reports == nil {
		s.Reports = make(map[string]int64)
	}

	s.Reports[name] = writtenAt
}

// RemoveReport removes a report entry from the state.
func (s *State) RemoveReport(name string) {
	delete(s.Reports, name)
}
```

- [ ] **Step 2: Extend `paths.go`**

Modify `slowmo/sync/paths.go`. Add a constant and three new helpers anywhere after the existing `ticketsDir` constant.

Add the constant near the top with the other consts:

```go
const reportsSubdir = "reports"
```

Add these helpers above `TrashDir`:

```go
// ReportsDir returns the directory holding generated report Markdown files.
// It sits at <baseDir>/reports/, parallel to the tickets tree.
func ReportsDir(baseDir string) string {
	return filepath.Join(baseDir, reportsSubdir)
}

// ReportPath returns the path to a single report's Markdown file.
func ReportPath(baseDir, name string) string {
	return filepath.Join(ReportsDir(baseDir), name+".md")
}

// ReportsTrashDir returns the trash directory for removed report files.
func ReportsTrashDir(baseDir string) string {
	return filepath.Join(ReportsDir(baseDir), ".trash")
}
```

- [ ] **Step 3: Verify it builds**

```bash
go build ./slowmo/sync/...
```

Expected: no errors.

- [ ] **Step 4: Commit**

```bash
git add slowmo/sync/state.go slowmo/sync/paths.go
git commit -m "track report names in sync state and add report path helpers"
```

---

## Task 11: Sync pull integration

**Files:**
- Modify: `slowmo/sync/pull.go`
- Create: `slowmo/sync/pull_test.go`

- [ ] **Step 1: Write the failing test**

Create `slowmo/sync/pull_test.go`:

```go
package sync //nolint:testpackage // tests need access to package internals

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"git.sr.ht/~mr_mattr/slowmonster/api"
)

func TestWriteReportsCreatesFiles(t *testing.T) {
	t.Parallel()

	baseDir := t.TempDir()
	state := &State{Reports: make(map[string]int64)}

	executed := []*api.ExecutedReport{
		{
			Name:        "weekly",
			GeneratedAt: time.Date(2026, 4, 28, 12, 0, 0, 0, time.UTC).UnixNano(),
			Entries: []*api.ExecutedEntry{
				{
					TicketId:          "00000000-0000-0000-0000-000011111111",
					TicketDescription: "Tckt",
					Metric:            "time",
					Style:             "total",
					Period:            "day",
					Goal:              1,
					Value:             0.5,
				},
			},
		},
	}

	if err := writeReports(baseDir, executed, state, time.UTC); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	got, err := os.ReadFile(filepath.Join(baseDir, "reports", "weekly.md"))
	if err != nil {
		t.Fatalf("expected weekly.md to be written: %v", err)
	}

	if !strings.Contains(string(got), "# weekly") {
		t.Errorf("missing header in:\n%s", got)
	}

	if _, ok := state.Reports["weekly"]; !ok {
		t.Errorf("expected state.Reports to include 'weekly'; got %+v", state.Reports)
	}
}

func TestWriteReportsTrashesRemoved(t *testing.T) {
	t.Parallel()

	baseDir := t.TempDir()

	// Pre-create a stale report file and matching state entry.
	if err := os.MkdirAll(filepath.Join(baseDir, "reports"), 0o700); err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	stalePath := filepath.Join(baseDir, "reports", "stale.md")
	if err := os.WriteFile(stalePath, []byte("# stale\n"), 0o600); err != nil {
		t.Fatalf("write stale: %v", err)
	}

	state := &State{Reports: map[string]int64{"stale": 1}}

	if err := writeReports(baseDir, nil, state, time.UTC); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if _, err := os.Stat(stalePath); !os.IsNotExist(err) {
		t.Errorf("stale.md should have been moved; stat err=%v", err)
	}

	if _, ok := state.Reports["stale"]; ok {
		t.Errorf("expected stale removed from state.Reports; got %+v", state.Reports)
	}

	matches, _ := filepath.Glob(filepath.Join(baseDir, "reports", ".trash", "stale_*.md"))
	if len(matches) != 1 {
		t.Errorf("expected 1 trashed file, got %d (%v)", len(matches), matches)
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

```bash
go test ./slowmo/sync/...
```

Expected: build fails — `undefined: writeReports`.

- [ ] **Step 3: Modify `pull.go` to integrate reports**

Modify `slowmo/sync/pull.go`. Three changes:

3a. Update the `PullClient` interface (line 16) to include `client.ReportClient`:

```go
// PullClient combines the client interfaces needed for pulling.
type PullClient interface {
	client.TicketClient
	client.TimeClient
	client.AmountClient
	client.ReportClient
}
```

3b. Add a new import at the top of the file:

```go
import (
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"time"

	"git.sr.ht/~mr_mattr/slowmonster/api"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/client"
	slowmoreports "git.sr.ht/~mr_mattr/slowmonster/slowmo/reports"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/tickets"
)
```

3c. In `Pull`, after `trashRemovedTickets` (around line 113) and before `state.LastPull = time.Now().UnixNano()` (line 117), insert:

```go
	executed, err := c.RunReports()
	if err != nil {
		return fmt.Errorf("running reports: %w", err)
	}

	if err := writeReports(baseDir, executed, state, loc); err != nil {
		return fmt.Errorf("writing reports: %w", err)
	}
```

3d. Add the `writeReports` function at the bottom of `pull.go`:

```go
// writeReports renders each executed report to Markdown under <baseDir>/reports/,
// updates state, and trashes any local report file whose name no longer
// appears in the response.
func writeReports(baseDir string, executed []*api.ExecutedReport, state *State, loc *time.Location) error {
	reportsDir := ReportsDir(baseDir)

	if err := os.MkdirAll(reportsDir, 0o700); err != nil {
		return fmt.Errorf("creating reports directory: %w", err)
	}

	serverNames := make(map[string]bool, len(executed))

	for _, r := range executed {
		data := slowmoreports.RenderMarkdown(r, loc)

		if err := os.WriteFile(ReportPath(baseDir, r.GetName()), data, 0o600); err != nil {
			return fmt.Errorf("writing report %s: %w", r.GetName(), err)
		}

		serverNames[r.GetName()] = true

		state.SetReport(r.GetName(), time.Now().UnixNano())
	}

	for name := range state.Reports {
		if serverNames[name] {
			continue
		}

		if err := trashReport(baseDir, name); err != nil {
			slog.Warn("failed to trash removed report", "name", name, "error", err)
		}

		state.RemoveReport(name)
	}

	return nil
}

func trashReport(baseDir, name string) error {
	trashBase := ReportsTrashDir(baseDir)
	if err := os.MkdirAll(trashBase, 0o700); err != nil {
		return fmt.Errorf("creating trash directory: %w", err)
	}

	src := ReportPath(baseDir, name)
	dst := filepath.Join(trashBase, fmt.Sprintf("%s_%d.md", name, time.Now().UnixNano()))

	if err := os.Rename(src, dst); err != nil {
		return fmt.Errorf("moving %s to trash: %w", name, err)
	}

	return nil
}
```

- [ ] **Step 4: Run test to verify it passes**

```bash
go test ./slowmo/sync/...
```

Expected: PASS for both new tests; existing tests still pass.

- [ ] **Step 5: Verify whole project builds and tests pass**

```bash
go build ./... && just test
```

Expected: all tests pass.

- [ ] **Step 6: Commit**

```bash
git add slowmo/sync/pull.go slowmo/sync/pull_test.go
git commit -m "render reports during sync pull and trash removed reports"
```

---

## Task 12: End-to-end manual verification

The new code path is now wired up. This task confirms the integration works against the real DB and that the user-facing experience matches the spec.

- [ ] **Step 1: Bring up the dev environment**

```bash
just clear-dev
just dev
```

Expected: dev DB running with migrations applied (including 16). Server reachable.

In a separate terminal, seed the dev DB and install the CLI:

```bash
just seed
just install
```

- [ ] **Step 2: Log in as the seed user**

```bash
slowmo login
```

Use seed credentials. Then verify connectivity:

```bash
slowmo list
```

Expected: prints seeded tickets without error.

- [ ] **Step 3: Create a report interactively**

```bash
slowmo report create
```

Walk through the prompts. Pick any seeded ticket; for each entry try a different `(metric, style, period)` combination so the renderer's branches are all exercised. Add 2–3 entries.

Expected output (paraphrased): `Created "weekly-review" with 3 entries.`

- [ ] **Step 4: List reports**

```bash
slowmo report list
```

Expected: one line per report with `(N entries)`.

- [ ] **Step 5: Pull and inspect the rendered Markdown**

```bash
slowmo sync pull
ls -1 ~/.local/share/slowmo/reports/
cat ~/.local/share/slowmo/reports/weekly-review.md
```

Expected:
- `~/.local/share/slowmo/reports/weekly-review.md` exists.
- File starts with `# weekly-review`, has a `_Generated …_` line, then the table.
- Each row's value cell is formatted by `(style, metric)` per the spec.
- `Δ` is signed; values under goal are negative.

- [ ] **Step 6: Verify ticket-name with pipes is escaped**

If none of the seeded tickets contain `|`, edit one's description in the UI or DB to include a pipe, run `sync pull` again, and check the Markdown still renders as a clean table (the pipe should appear as `\|`).

- [ ] **Step 7: Delete a report and re-pull**

```bash
slowmo report delete weekly-review
slowmo sync pull
ls -1 ~/.local/share/slowmo/reports/
ls -1 ~/.local/share/slowmo/reports/.trash/
```

Expected:
- `weekly-review.md` no longer in `reports/`.
- `reports/.trash/weekly-review_<nanos>.md` exists.
- `state.json` (in `~/.local/share/slowmo/tickets/`) no longer lists `weekly-review` under `reports`.

- [ ] **Step 8: Verify duplicate name rejected**

```bash
slowmo report create
# pick same name as existing report
```

Expected: server returns `AlreadyExists` from the unique constraint; CLI surfaces the error.

- [ ] **Step 9: Spot-check `RunReports` zero-activity case**

Create a report whose ticket has no time/amount activity in the chosen window. Run `sync pull`. Expected: the report file renders the row with `Value` of `0:00` (time) or `0.00` (amount), and `Δ` equal to negative goal.

- [ ] **Step 10: Optional cleanup**

If desired, remove test reports:

```bash
slowmo report list | awk '{print $1}' | xargs -I{} slowmo report delete {}
```
