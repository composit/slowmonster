# Average Report Type Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add a new `average` value to `slowmo report --type` that, for each selected ticket, shows total and per-day average of time and amounts over three rolling windows (last 1 day, 7 days, 30 days) anchored at `--end` (or now).

**Architecture:** Thin orchestrator on top of existing aggregation. Backend adds a `reportAverage` branch in `GetTotals` that loops the three windows and reuses the existing `aggregateTotals`/`buildTotalsQuery` primitives — subtree rollup comes along for free. The wire format is unchanged: each window reuses the existing `{start, end, total}` triple. Display branches on the type and derives label + average from the range.

**Tech Stack:** Go, pgx/v5, Cobra CLI, spf13/pflag. Uses existing `slowmo/reports`, `slowmo/cmd`, `internal/tickets`, `internal/database` packages.

**Spec:** `docs/superpowers/specs/2026-04-22-average-report-type-design.md`

**Deferred scope:** DB integration tests for backend behavior (windowing, subtree rollup, padding). The repo has no `//go:build integrationTest` harness. Adding one is a separate plan. For this feature: unit-test the display layer where formatting bugs hide, and manually verify backend correctness against the dev DB in Task 8.

---

## File Structure

| File | Action | Responsibility |
|------|--------|----------------|
| `internal/tickets/report.go` | Modify | Add `reportAverage`, `averageWindows`, hoist aggregation configs into helpers, dispatch to new `getAverages` |
| `slowmo/reports/ticket_totals.go` | Modify | Branch on `"average"` report type; render windowed totals with per-day averages |
| `slowmo/reports/ticket_totals_test.go` | Modify | Add a test case for average rendering |
| `slowmo/cmd/report.go` | Modify | Update `--type` help text; skip default `--start` when type is `average` |

---

## Task 1: Hoist aggregation configs into helpers (prep refactor)

**Files:**
- Modify: `internal/tickets/report.go:55-100`

**Why:** `getAverages` (Task 3) needs the same `timeCfg`/`amountCfg` values that `GetTotals` defines as locals. Extracting them into helpers avoids duplication and keeps the apply closures readable.

- [ ] **Step 1: Extract `timeAggCfg` and `amountAggCfg` helpers**

In `internal/tickets/report.go`, replace lines 55-100 of `GetTotals` with this. The two new helpers go **above** `GetTotals`.

```go
func timeAggCfg() reportAggConfig {
	return reportAggConfig{
		table:   "times",
		dateCol: "started_at",
		sumExpr: "SUM(EXTRACT(EPOCH FROM (COALESCE(ended_at, NOW()) - started_at)) / 3600)",
		apply: func(tt *TicketTotals, row ticketRowTotal) {
			tt.TimeTotal += row.Total
			tt.TimeTotals = append(tt.TimeTotals, ReportTotal{
				StartTime: row.PeriodStart,
				EndTime:   row.PeriodEnd,
				Total:     row.Total,
			})
		},
	}
}

func amountAggCfg() reportAggConfig {
	return reportAggConfig{
		table:   "amounts",
		dateCol: "amounted_at",
		sumExpr: "SUM(amount)",
		apply: func(tt *TicketTotals, row ticketRowTotal) {
			tt.AmountTotal += row.Total
			tt.AmountTotals = append(tt.AmountTotals, ReportTotal{
				StartTime: row.PeriodStart,
				EndTime:   row.PeriodEnd,
				Total:     row.Total,
			})
		},
	}
}

// GetTotals returns aggregated time and amount totals for tickets within a date range.
func GetTotals(ctx context.Context, userID uuid.UUID, ticketIDs []uuid.UUID, start, end time.Time, reportType string) ([]TicketTotals, error) {
	results := map[uuid.UUID]*TicketTotals{}

	if err := aggregateTotals(ctx, userID, ticketIDs, start, end, reportType, results, timeAggCfg()); err != nil {
		return nil, fmt.Errorf("getting time totals: %w", err)
	}

	if err := aggregateTotals(ctx, userID, ticketIDs, start, end, reportType, results, amountAggCfg()); err != nil {
		return nil, fmt.Errorf("getting amount totals: %w", err)
	}

	totals := make([]TicketTotals, 0, len(results))
	for _, t := range results {
		totals = append(totals, *t)
	}

	return totals, nil
}
```

- [ ] **Step 2: Verify build and tests pass (pure refactor)**

Run: `cd /home/matt/codes/src/sr.ht/mr_mattr/slowmonster && go build ./... && just test`
Expected: All existing tests pass. No behavior change.

- [ ] **Step 3: Commit**

```bash
git add internal/tickets/report.go
git -c include.path=$HOME/.config/codetyper/gitconfig commit -m "refactor: hoist aggregation configs into helpers"
```

---

## Task 2: Add `reportAverage` constant and window table

**Files:**
- Modify: `internal/tickets/report.go:14-18`

- [ ] **Step 1: Add the constant and window list**

Replace lines 14-18 of `internal/tickets/report.go`:

```go
const (
	reportTotal   = "total"
	reportDaily   = "daily"
	reportWeekly  = "weekly"
	reportMonthly = "monthly"
	reportAverage = "average"
)

// averageWindows lists the rolling windows used by the "average" report type,
// anchored at the end time and measured in fixed wall-clock durations.
var averageWindows = []time.Duration{ //nolint:gochecknoglobals // read-only window list
	24 * time.Hour,
	7 * 24 * time.Hour,
	30 * 24 * time.Hour,
}
```

Note: this adds `reportTotal` as a named constant (previously the default case used a string literal implicitly). It's still just `"total"` — nothing wire-facing changes.

- [ ] **Step 2: Verify build**

Run: `cd /home/matt/codes/src/sr.ht/mr_mattr/slowmonster && go build ./...`
Expected: Builds cleanly.

- [ ] **Step 3: Commit**

```bash
git add internal/tickets/report.go
git -c include.path=$HOME/.config/codetyper/gitconfig commit -m "add reportAverage constant and averageWindows table"
```

---

## Task 3: Implement `getAverages` dispatcher

**Files:**
- Modify: `internal/tickets/report.go` (inside `GetTotals`, plus new function)

- [ ] **Step 1: Add dispatch in `GetTotals`**

At the top of `GetTotals` (just after the `results` map initialization), add the dispatch:

```go
func GetTotals(ctx context.Context, userID uuid.UUID, ticketIDs []uuid.UUID, start, end time.Time, reportType string) ([]TicketTotals, error) {
	results := map[uuid.UUID]*TicketTotals{}

	if reportType == reportAverage {
		return getAverages(ctx, userID, ticketIDs, end)
	}

	if err := aggregateTotals(ctx, userID, ticketIDs, start, end, reportType, results, timeAggCfg()); err != nil {
		return nil, fmt.Errorf("getting time totals: %w", err)
	}

	if err := aggregateTotals(ctx, userID, ticketIDs, start, end, reportType, results, amountAggCfg()); err != nil {
		return nil, fmt.Errorf("getting amount totals: %w", err)
	}

	totals := make([]TicketTotals, 0, len(results))
	for _, t := range results {
		totals = append(totals, *t)
	}

	return totals, nil
}
```

The `start` parameter is deliberately ignored for `reportAverage`.

- [ ] **Step 2: Implement `getAverages` (without padding — padding is Task 4)**

Append to `internal/tickets/report.go`:

```go
// getAverages returns per-window totals for each ticket's time and amount
// activity in the last 1, 7, and 30 days ending at the anchor.
//
// It reuses aggregateTotals with reportTotal for each window so subtree
// rollup and the established query path apply unchanged.
func getAverages(ctx context.Context, userID uuid.UUID, ticketIDs []uuid.UUID, anchor time.Time) ([]TicketTotals, error) {
	results := map[uuid.UUID]*TicketTotals{}

	for _, dur := range averageWindows {
		windowStart := anchor.Add(-dur)

		if err := aggregateTotals(ctx, userID, ticketIDs, windowStart, anchor, reportTotal, results, timeAggCfg()); err != nil {
			return nil, fmt.Errorf("getting time totals for %s window: %w", dur, err)
		}

		if err := aggregateTotals(ctx, userID, ticketIDs, windowStart, anchor, reportTotal, results, amountAggCfg()); err != nil {
			return nil, fmt.Errorf("getting amount totals for %s window: %w", dur, err)
		}
	}

	// Scalar TimeTotal/AmountTotal intentionally left at their accumulated
	// values here; Task 4 will pad missing windows and reset these to zero
	// since there is no single meaningful total across three overlapping
	// windows.

	totals := make([]TicketTotals, 0, len(results))
	for _, t := range results {
		totals = append(totals, *t)
	}

	return totals, nil
}
```

- [ ] **Step 3: Verify build**

Run: `cd /home/matt/codes/src/sr.ht/mr_mattr/slowmonster && go build ./...`
Expected: Builds cleanly.

- [ ] **Step 4: Commit**

```bash
git add internal/tickets/report.go
git -c include.path=$HOME/.config/codetyper/gitconfig commit -m "add getAverages dispatcher for average report type"
```

---

## Task 4: Zero-pad missing windows (asymmetric)

**Files:**
- Modify: `internal/tickets/report.go` (inside `getAverages`, add helper)

**Goal:** Each ticket's `TimeTotals` is padded to 3 entries iff it has any non-zero time row; same independently for `AmountTotals`. This prevents rendering a spurious all-zero `Time:` block for a ticket that has only amounts (and vice versa). Scalars `TimeTotal`/`AmountTotal` are reset to zero so the display won't print the old-style single-line section headers.

- [ ] **Step 1: Add `padAverageWindows` helper**

Append to `internal/tickets/report.go`:

```go
// padAverageWindows ensures every ticket has exactly three rows per
// aggregation (in 1d → 7d → 30d order), but only when that aggregation
// already has at least one row. Scalars are reset since there is no
// meaningful single total across three overlapping windows.
func padAverageWindows(results map[uuid.UUID]*TicketTotals, anchor time.Time) {
	for _, tt := range results {
		tt.TimeTotal = 0
		tt.AmountTotal = 0

		if len(tt.TimeTotals) > 0 {
			tt.TimeTotals = padWindows(tt.TimeTotals, anchor)
		}

		if len(tt.AmountTotals) > 0 {
			tt.AmountTotals = padWindows(tt.AmountTotals, anchor)
		}
	}
}

// padWindows returns a slice of exactly len(averageWindows) ReportTotals in
// 1d → 7d → 30d order. Missing windows are filled with zero totals covering
// the correct range.
func padWindows(existing []ReportTotal, anchor time.Time) []ReportTotal {
	byDuration := map[time.Duration]ReportTotal{}
	for _, r := range existing {
		byDuration[r.EndTime.Sub(r.StartTime)] = r
	}

	padded := make([]ReportTotal, 0, len(averageWindows))
	for _, dur := range averageWindows {
		if r, ok := byDuration[dur]; ok {
			padded = append(padded, r)
			continue
		}
		padded = append(padded, ReportTotal{
			StartTime: anchor.Add(-dur),
			EndTime:   anchor,
			Total:     0,
		})
	}

	return padded
}
```

- [ ] **Step 2: Call `padAverageWindows` in `getAverages`**

Modify `getAverages` — between the final window loop and the `totals` slice build:

```go
	padAverageWindows(results, anchor)

	totals := make([]TicketTotals, 0, len(results))
	for _, t := range results {
		totals = append(totals, *t)
	}

	return totals, nil
```

Also remove the now-outdated comment about the scalars (the one beginning "Scalar TimeTotal/AmountTotal intentionally left…") since that's what `padAverageWindows` does.

- [ ] **Step 3: Verify build**

Run: `cd /home/matt/codes/src/sr.ht/mr_mattr/slowmonster && go build ./...`
Expected: Builds cleanly.

- [ ] **Step 4: Commit**

```bash
git add internal/tickets/report.go
git -c include.path=$HOME/.config/codetyper/gitconfig commit -m "zero-pad missing windows per-aggregation for average report"
```

---

## Task 5: Display — add `average` branch (TDD)

**Files:**
- Modify: `slowmo/reports/ticket_totals_test.go`
- Modify: `slowmo/reports/ticket_totals.go`

### Subtask 5a: Write the failing test

- [ ] **Step 1: Inspect the existing test helper**

Read: `slowmo/testhelper/interactor.go` to confirm the `Returner` UI double captures `Displayf` output.

If `Returner` does not expose the captured output as a string, you'll need a small test double. Below assumes it has a method like `Output() string` or a public `Buffer` field. Adjust the assertions if the helper uses a different accessor.

If no such accessor exists, define a local test double in `slowmo/reports/ticket_totals_test.go` instead of using `Returner`:

```go
type capturingUI struct {
	buf bytes.Buffer
	loc *time.Location
}

func (u *capturingUI) Displayf(format string, args ...any) {
	fmt.Fprintf(&u.buf, format, args...)
}

func (u *capturingUI) Displayln(s string) {
	fmt.Fprintln(&u.buf, s)
}

func (u *capturingUI) Location() *time.Location { return u.loc }

// Satisfy any other ui.Interactor methods with no-op stubs. Grep for the
// interface definition in slowmo/ui and copy the signatures needed.
```

Use whichever path (existing `Returner` with an accessor, or `capturingUI`) makes the test assertable.

- [ ] **Step 2: Add the average-rendering test**

Append to `slowmo/reports/ticket_totals_test.go`:

```go
func TestReportAverage(t *testing.T) {
	t.Parallel()

	anchor := time.Date(2026, 4, 22, 12, 0, 0, 0, time.UTC)

	// Time totals: 1d=1.5h, 7d=15.75h, 30d=52.5h. Expected averages:
	// 1d avg = 1.5/1  = 1.5h  → "1:30"
	// 7d avg = 15.75/7 = 2.25h → "2:15"
	// 30d avg = 52.5/30 = 1.75h → "1:45"
	timeRows := []*api.Total{
		{StartTime: anchor.Add(-24 * time.Hour).UnixNano(), EndTime: anchor.UnixNano(), Total: 1.5},
		{StartTime: anchor.Add(-7 * 24 * time.Hour).UnixNano(), EndTime: anchor.UnixNano(), Total: 15.75},
		{StartTime: anchor.Add(-30 * 24 * time.Hour).UnixNano(), EndTime: anchor.UnixNano(), Total: 52.5},
	}

	amountRows := []*api.Total{
		{StartTime: anchor.Add(-24 * time.Hour).UnixNano(), EndTime: anchor.UnixNano(), Total: 12.5},
		{StartTime: anchor.Add(-7 * 24 * time.Hour).UnixNano(), EndTime: anchor.UnixNano(), Total: 87.5},
		{StartTime: anchor.Add(-30 * 24 * time.Hour).UnixNano(), EndTime: anchor.UnixNano(), Total: 375.0},
	}

	c := &TestReportClient{
		Reports: []*api.TotalReport{
			{
				TicketId:     "ticket-1",
				Description:  "Test ticket",
				TimeTotals:   timeRows,
				AmountTotals: amountRows,
			},
		},
	}

	u := &capturingUI{loc: time.UTC}

	if err := reports.TicketTotals(c, u, []string{"ticket-1"}, time.Time{}, anchor, "average"); err != nil {
		t.Fatalf("TicketTotals returned error: %v", err)
	}

	out := u.buf.String()

	wantSubstrings := []string{
		"ticket-1 - Test ticket",
		"Time:",
		"last 1d:  1:30 (avg 1:30/day)",
		"last 7d:  15:45 (avg 2:15/day)",
		"last 30d: 52:30 (avg 1:45/day)",
		"Amount:",
		"last 1d:  12.50 (avg 12.50/day)",
		"last 7d:  87.50 (avg 12.50/day)",
		"last 30d: 375.00 (avg 12.50/day)",
	}

	for _, want := range wantSubstrings {
		if !strings.Contains(out, want) {
			t.Errorf("output missing %q\nfull output:\n%s", want, out)
		}
	}
}
```

You'll also need to update the `import` block of this test file:

```go
import (
	"bytes"
	"fmt"
	"strings"
	"testing"
	"time"

	"git.sr.ht/~mr_mattr/slowmonster/api"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/reports"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/testhelper"
)
```

(Keep `testhelper` in imports only if the existing test still uses it; otherwise remove.)

- [ ] **Step 3: Run the test and verify it FAILS**

Run: `cd /home/matt/codes/src/sr.ht/mr_mattr/slowmonster && go test -race ./slowmo/reports/ -run TestReportAverage -v`
Expected: FAIL. The assertion messages will point at missing `last 1d:` / `avg` substrings because `TicketTotals` does not yet know about the `average` type.

### Subtask 5b: Implement the display branch

- [ ] **Step 4: Refactor `TicketTotals` to branch on report type**

Replace the entire body of `TicketTotals` in `slowmo/reports/ticket_totals.go` (lines 39-89) with:

```go
// TicketTotals retrieves and displays the report information.
func TicketTotals(
	c client.ReportClient,
	u ui.Interactor,
	tIDs []string,
	start time.Time,
	end time.Time,
	reportType string,
) error {
	q := api.TotalsQuery{
		TicketIds:  tIDs,
		Start:      start.UnixNano(),
		End:        end.UnixNano(),
		ReportType: reportType,
	}

	rs, err := c.TicketTotals(&q)
	if err != nil {
		return fmt.Errorf("error getting report from the API: %w", err)
	}

	reports := make([]TicketReport, len(rs))
	for i, r := range rs {
		reports[i] = aToTicketReport(r)
	}

	for _, t := range reports {
		u.Displayf("%s - %s\n", t.TicketID, t.Description)

		if reportType == "average" {
			renderAverage(u, t)
		} else {
			renderTotals(u, t)
		}

		u.Displayln("#################")
	}

	return nil
}

func renderTotals(u ui.Interactor, t TicketReport) {
	if t.TimeTotal != 0.0 {
		u.Displayf("Time: %s\n", formatHoursMinutes(t.TimeTotal))
	}

	for _, total := range t.TimeTotals {
		u.Displayf(
			"  %s - %s: %s\n",
			display.ShortDateTimeStr(&total.StartTime, u.Location()),
			display.ShortDateTimeStr(&total.EndTime, u.Location()),
			formatHoursMinutes(total.Total),
		)
	}

	if t.AmountTotal != 0.0 {
		u.Displayf("Amount: %.2f\n", t.AmountTotal)
	}

	for _, total := range t.AmountTotals {
		u.Displayf(
			"  %s - %s: %.2f\n",
			display.ShortDateTimeStr(&total.StartTime, u.Location()),
			display.ShortDateTimeStr(&total.EndTime, u.Location()),
			total.Total,
		)
	}
}

func renderAverage(u ui.Interactor, t TicketReport) {
	if len(t.TimeTotals) > 0 {
		u.Displayln("Time:")
		for _, row := range t.TimeTotals {
			days := windowDays(row.StartTime, row.EndTime)
			u.Displayf(
				"  last %s: %s (avg %s/day)\n",
				windowLabel(days),
				formatHoursMinutes(row.Total),
				formatHoursMinutes(row.Total/days),
			)
		}
	}

	if len(t.AmountTotals) > 0 {
		u.Displayln("Amount:")
		for _, row := range t.AmountTotals {
			days := windowDays(row.StartTime, row.EndTime)
			u.Displayf(
				"  last %s: %.2f (avg %.2f/day)\n",
				windowLabel(days),
				row.Total,
				row.Total/days,
			)
		}
	}
}

func windowDays(start, end time.Time) float64 {
	return end.Sub(start).Hours() / 24
}

func windowLabel(days float64) string {
	return fmt.Sprintf("%dd", int(math.Round(days)))
}
```

Update the import block of `ticket_totals.go` to add `"math"`:

```go
import (
	"fmt"
	"math"
	"time"

	"git.sr.ht/~mr_mattr/slowmonster/api"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/client"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/display"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/ui"
)
```

Note on alignment: the display block spec showed columns aligned for visual pleasantness (`last 1d: ` vs `last 30d:`). This implementation produces unaligned output. If alignment matters, it can be added later by padding `windowLabel` to fixed width — but visual alignment wasn't one of the spec's stated requirements, and unaligned output is simpler.

- [ ] **Step 5: Run the test and verify it PASSES**

Run: `cd /home/matt/codes/src/sr.ht/mr_mattr/slowmonster && go test -race ./slowmo/reports/ -run TestReportAverage -v`
Expected: PASS.

- [ ] **Step 6: Run the full reports test suite to verify no regressions**

Run: `cd /home/matt/codes/src/sr.ht/mr_mattr/slowmonster && go test -race ./slowmo/reports/ -v`
Expected: All tests pass (including the pre-existing `TestReport`).

- [ ] **Step 7: Commit**

```bash
git add slowmo/reports/ticket_totals.go slowmo/reports/ticket_totals_test.go
git -c include.path=$HOME/.config/codetyper/gitconfig commit -m "display average report with per-window totals and per-day averages"
```

---

## Task 6: CLI — update help text and skip default start for average

**Files:**
- Modify: `slowmo/cmd/report.go:43-65`

- [ ] **Step 1: Update `--type` help text**

In `slowmo/cmd/report.go`, change line 64:

```go
	cmd.Flags().StringVar(&reportType, "type", "total", "report type (total,daily,weekly,monthly,average)")
```

- [ ] **Step 2: Skip default `--start` for average**

Wrap the default-start block (lines 43-46) so it doesn't set a default when the type is `average`. Replace the current block:

```go
			st, err := parseTime(startTime, app.UI.Location())
			if err != nil {
				return err
			}

			if st.IsZero() && reportType != "average" {
				now := time.Now().In(app.UI.Location())
				st = time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, app.UI.Location())
			}
```

The backend ignores `start` for `reportAverage`, so leaving it as `time.Time{}` (zero) is correct. A user who passes `--start` with `--type average` also has their value ignored silently — matches the spec.

- [ ] **Step 3: Verify build**

Run: `cd /home/matt/codes/src/sr.ht/mr_mattr/slowmonster && go build ./...`
Expected: Builds cleanly.

- [ ] **Step 4: Commit**

```bash
git add slowmo/cmd/report.go
git -c include.path=$HOME/.config/codetyper/gitconfig commit -m "cli: expose average report type and skip default start"
```

---

## Task 7: Lint and full test pass

- [ ] **Step 1: Format**

Run: `cd /home/matt/codes/src/sr.ht/mr_mattr/slowmonster && just format`
Expected: Any formatting fix-ups applied in place.

- [ ] **Step 2: Lint**

Run: `cd /home/matt/codes/src/sr.ht/mr_mattr/slowmonster && just lint`
Expected: No errors. Fix any lint findings (common: `//nolint` comments on the new global, import ordering, unused-name warnings).

- [ ] **Step 3: Full test suite**

Run: `cd /home/matt/codes/src/sr.ht/mr_mattr/slowmonster && just test`
Expected: All tests pass.

- [ ] **Step 4: Commit any lint/format fixes (if any)**

```bash
git status
# if there are changes from format/lint:
git add -u
git -c include.path=$HOME/.config/codetyper/gitconfig commit -m "chore: lint and format fixes for average report"
```

---

## Task 8: Manual verification against dev DB

This task substitutes for deferred integration tests. The dev environment (`just dev`) spins up Postgres + server; the `slowmo` CLI talks to it.

- [ ] **Step 1: Rebuild and install the CLI**

Run: `cd /home/matt/codes/src/sr.ht/mr_mattr/slowmonster && just install`
Expected: `slowmo` binary rebuilt into `$GOPATH/bin`.

- [ ] **Step 2: Ensure the dev stack is running**

If not already running: `cd /home/matt/codes/src/sr.ht/mr_mattr/slowmonster && just dev` (in a separate terminal).
Authenticate as needed (session token refresh if required — check `slowmo status` or similar).

- [ ] **Step 3: Seed a ticket with times and amounts across multiple windows**

Use the CLI to:
1. Create a parent ticket and a child ticket (`slowmo ticket add …`).
2. Log time entries on the child at these offsets from now: ~30 minutes ago, ~3 days ago, ~20 days ago, ~60 days ago.
3. Log amount entries on the child at comparable offsets.

If the CLI doesn't easily support backdated entries, you can insert times/amounts directly via `psql` into the dev DB — the schema is `times(ticket_id, user_id, started_at, ended_at, …)` and `amounts(ticket_id, user_id, amounted_at, amount, …)`.

- [ ] **Step 4: Run the new report and verify output**

Run: `slowmo report --type average --ticket-ids <parent-uuid>`

**Verify**:
- Output shows the parent ticket header.
- Three `last Nd:` rows appear under `Time:` with 1d/7d/30d labels.
- Three `last Nd:` rows appear under `Amount:`.
- The 60-day-old entries are NOT included in any window.
- The 20-day-old entry appears in the 30d totals but not 7d or 1d.
- The 3-day entry appears in 7d and 30d but not 1d.
- The 30-minute entry appears in all three.
- Subtree rollup: the parent's numbers reflect the child's entries (because the child's entries were the only ones logged).
- Per-day averages divide by 1, 7, 30 respectively.

- [ ] **Step 5: Verify `--start` ignored behavior**

Run: `slowmo report --type average --ticket-ids <parent-uuid> --start 2020-01-01T00:00:00`
Expected: Identical output to Step 4 — the `--start` flag has no effect on average reports.

- [ ] **Step 6: Verify anchor override via `--end`**

Run: `slowmo report --type average --ticket-ids <parent-uuid> --end 2026-03-15T00:00:00` (or another past date).
Expected: Windows now end at the provided anchor. Entries younger than that anchor won't appear; entries from ~3 months ago may appear where they previously did not.

- [ ] **Step 7: Verify a ticket with only amounts renders no `Time:` block**

Create a third ticket with only an amount entry (no times) in the last 30 days. Run the report for it.
Expected: Only the `Amount:` block appears. No empty `Time:` block with 0:00 rows.

If all the above match, the feature is correct.

---

## Self-review notes

Spec coverage check performed against `docs/superpowers/specs/2026-04-22-average-report-type-design.md`:

| Spec section | Covered by |
|--------------|-----------|
| CLI: `--type average` | Task 6 |
| CLI: `--end` as anchor, default now | Existing code at `cmd/report.go:53-55` (unchanged) |
| CLI: `--start` ignored | Task 6 (no default), Task 3 (backend ignores) |
| CLI: help text | Task 6 |
| Windows: 1d/7d/30d rolling, fixed durations | Task 2 (`averageWindows`) |
| Display: format, section headers, padding | Task 5 |
| Backend: `reportAverage`, dispatch, window loop | Tasks 2–4 |
| Backend: subtree rollup works | Inherent via `aggregateTotals` reuse (no code needed) |
| Backend: scalars left at zero under average | Task 4 (`padAverageWindows` resets them) |
| Backend: asymmetric padding | Task 4 |
| Integration tests | **Deferred** (documented in the plan header) |
| Display unit tests | Task 5 |
| Edge case — no activity in any window: ticket not printed | Implicit (`results` map never gets an entry); verified in manual Task 8 |
| Edge case — activity in some windows | Task 4 padding; verified in manual Task 8 |
| Edge case — future anchor | Honored transparently; verified in Task 8 Step 6 |
| Edge case — DST | Windows use fixed `time.Duration` (Task 2) |
| Non-goals | All excluded from plan |

No placeholders. All types and function names are consistent across tasks (`reportAverage`, `averageWindows`, `getAverages`, `padAverageWindows`, `padWindows`, `timeAggCfg`, `amountAggCfg`, `renderAverage`, `renderTotals`, `windowDays`, `windowLabel`, `capturingUI`).
