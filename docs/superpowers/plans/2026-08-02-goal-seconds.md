# Goal Entry Formats + Seconds Storage Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Report-line time goals/values become seconds end to end (storage, wire, internals; hours only at display boundaries), and CLI goal entry accepts `1:30`, `90m`, `2h`, and bare-decimal hours.

**Architecture:** The SQL time aggregation stops dividing by 3600 so `tickets.GetTotals` returns seconds; the invoice package (the only hours consumer) converts at its boundary; `internal/reports` formats/parses seconds; a data-only migration multiplies existing time-metric goals by 3600. The gRPC/MCP surface keeps its numeric `goal`/`value` fields — only the unit semantics change.

**Tech Stack:** Go 1.26, PostgreSQL (golang-migrate, pgx NamedArgs), protobuf/gRPC, just recipes (`just test`, `just lint`, `just generate`).

**Spec:** `docs/superpowers/specs/2026-08-02-goal-seconds-design.md`

**Working directory:** `/home/matt/repos/slowmonster/trees/goal-seconds` (all paths below are relative to it; run all commands from it).

**Repo conventions that will bite you if ignored:**
- Tests live in `_test` packages (`reports_test`) unless they need unexported access (then `//nolint:testpackage`). Every test and subtest calls `t.Parallel()` — the `paralleltest` linter enforces it.
- `wsl` linter enforces blank lines after blocks/before returns — mimic the surrounding style exactly.
- Errors: exported sentinel (`ErrX = errors.New(...)`) + `fmt.Errorf("...: %w", ...)`.
- Run `just format` before committing if unsure about import grouping (`goimports -local git.sr.ht/~mr_mattr/slowmonster`).
- Lint any new code with `just lint` (golangci-lint + nilaway).

---

### Task 1: `ParseTimeGoal` parser

**Files:**
- Create: `internal/reports/parse.go`
- Create: `internal/reports/parse_test.go`

- [ ] **Step 1: Write the failing test**

Create `internal/reports/parse_test.go`:

```go
package reports_test

import (
	"errors"
	"math"
	"testing"

	"git.sr.ht/~mr_mattr/slowmonster/internal/reports"
)

func TestParseTimeGoal(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name  string
		input string
		want  float64
	}{
		{"bare integer is hours", "2", 7200},
		{"bare decimal is hours", "1.5", 5400},
		{"zero allowed", "0", 0},
		{"colon form", "1:30", 5400},
		{"colon form sub-hour", "0:45", 2700},
		{"colon form single-digit minutes", "1:05", 3900},
		{"duration minutes", "90m", 5400},
		{"duration hours", "2h", 7200},
		{"duration compound", "1h30m", 5400},
		{"duration decimal", "1.5h", 5400},
		{"duration seconds", "45s", 45},
		{"surrounding whitespace trimmed", " 1:30 ", 5400},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()

			got, err := reports.ParseTimeGoal(c.input)
			if err != nil {
				t.Fatalf("ParseTimeGoal(%q) unexpected error: %v", c.input, err)
			}

			if math.Abs(got-c.want) > 1e-9 {
				t.Errorf("ParseTimeGoal(%q) = %v, want %v", c.input, got, c.want)
			}
		})
	}
}

func TestParseTimeGoalRejects(t *testing.T) {
	t.Parallel()

	for _, input := range []string{
		"", "abc", "-2", "-2h", "-1:30", "1:75", "1:-5", "1:3:0", "1:", ":30", "1h x",
	} {
		t.Run(input, func(t *testing.T) {
			t.Parallel()

			_, err := reports.ParseTimeGoal(input)
			if err == nil {
				t.Fatalf("ParseTimeGoal(%q) expected error, got nil", input)
			}

			if !errors.Is(err, reports.ErrInvalidGoal) {
				t.Errorf("ParseTimeGoal(%q) error = %v, want ErrInvalidGoal", input, err)
			}
		})
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `just test -run TestParseTimeGoal ./internal/reports/...`
Expected: FAIL to compile — `undefined: reports.ParseTimeGoal`, `undefined: reports.ErrInvalidGoal`

- [ ] **Step 3: Write the implementation**

Create `internal/reports/parse.go`:

```go
package reports

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// ErrInvalidGoal is returned when a time goal string cannot be parsed.
var ErrInvalidGoal = errors.New("invalid time goal")

const (
	secondsPerHour   = 3600
	secondsPerMinute = 60
	maxMinutes       = 59
	colonParts       = 2
)

// ParseTimeGoal parses a time goal into seconds.
// Accepted forms:
//
//	bare decimal — hours: "2" → 7200, "1.5" → 5400
//	H:MM         — "1:30" → 5400, "0:45" → 2700 (MM must be 00–59)
//	Go duration  — "90m", "2h", "1h30m", "1.5h", "45s" (time.ParseDuration)
//
// Negative and unparseable inputs are rejected; zero is allowed.
func ParseTimeGoal(s string) (float64, error) {
	s = strings.TrimSpace(s)

	switch {
	case strings.Contains(s, ":"):
		return parseColonGoal(s)
	case strings.ContainsAny(s, "hms"):
		d, err := time.ParseDuration(s)
		if err != nil || d < 0 {
			return 0, fmt.Errorf("%w: %q", ErrInvalidGoal, s)
		}

		return d.Seconds(), nil
	}

	hours, err := strconv.ParseFloat(s, 64)
	if err != nil || hours < 0 {
		return 0, fmt.Errorf("%w: %q", ErrInvalidGoal, s)
	}

	return hours * secondsPerHour, nil
}

// parseColonGoal parses the "H:MM" form.
func parseColonGoal(s string) (float64, error) {
	parts := strings.Split(s, ":")
	if len(parts) != colonParts {
		return 0, fmt.Errorf("%w: %q", ErrInvalidGoal, s)
	}

	h, err := strconv.Atoi(parts[0])
	if err != nil || h < 0 {
		return 0, fmt.Errorf("%w: %q", ErrInvalidGoal, s)
	}

	m, err := strconv.Atoi(parts[1])
	if err != nil || m < 0 || m > maxMinutes {
		return 0, fmt.Errorf("%w: %q", ErrInvalidGoal, s)
	}

	return float64(h*secondsPerHour + m*secondsPerMinute), nil
}
```

Note: the empty string falls through to `strconv.ParseFloat("")`, which errors — no special case needed. `"1:-5"` is rejected because `Atoi("-5")` succeeds but `m < 0`. `"1h x"` fails `time.ParseDuration`.

- [ ] **Step 4: Run test to verify it passes**

Run: `just test -run TestParseTimeGoal ./internal/reports/...`
Expected: PASS

- [ ] **Step 5: Lint and commit**

```bash
just lint
git add internal/reports/parse.go internal/reports/parse_test.go
git commit -m "feat: add ParseTimeGoal for time goal entry formats"
```

---

### Task 2: `formatHoursMinutes` takes seconds

**Files:**
- Modify: `internal/reports/format.go`
- Modify: `internal/reports/format_test.go`

- [ ] **Step 1: Update the tests to express inputs in seconds**

In `internal/reports/format_test.go`, the rendered outputs stay identical — only numeric inputs change (hours → seconds; amount cases untouched).

In `TestFormatValue`, replace the cases slice with:

```go
	cases := []struct {
		name   string
		metric string
		style  string
		want   string
		value  float64
	}{
		{"time total hours+minutes", "time", "total", "1:30", 5400},
		{"time average per day", "time", "average", "0:15/day", 900},
		{"amount total two-decimal", "amount", "total", "12.50", 12.5},
		{"amount average per day", "amount", "average", "1.25/day", 1.25},
		{"unknown metric returns empty", "calories", "total", "", 99},
	}
```

In `TestFormatGoal`, replace the cases slice with:

```go
	cases := []struct {
		name   string
		metric string
		want   string
		goal   float64
	}{
		{"time renders hours+minutes", "time", "2:30", 9000},
		{"amount renders two-decimal", "amount", "7.00", 7.0},
	}
```

In `TestFormatDelta`, replace the cases slice with:

```go
	cases := []struct {
		name   string
		metric string
		style  string
		want   string
		value  float64
		goal   float64
	}{
		{"time total positive", "time", "total", "0:30", 9000, 7200},
		{"time total negative", "time", "total", "-1:00", 3600, 7200},
		{"time average per-day", "time", "average", "0:15/day", 1800, 900},
		{"amount total positive", "amount", "total", "2.00", 12.0, 10.0},
		{"amount total negative", "amount", "total", "-5.00", 5.0, 10.0},
		{"amount average per-day", "amount", "average", "0.50/day", 1.5, 1.0},
		{"unknown metric returns empty", "calories", "total", "", 1, 0},
		{"delta zero renders unsigned", "time", "total", "0:00", 7200, 7200},
	}
```

`TestPercent` and `TestFormatPercent` are unit-agnostic — leave them alone.

- [ ] **Step 2: Run tests to verify they fail**

Run: `just test -run 'TestFormatValue|TestFormatGoal|TestFormatDelta' ./internal/reports/...`
Expected: FAIL — e.g. `FormatValue("time","total",5400) = "90:00", want "1:30"`

- [ ] **Step 3: Convert `formatHoursMinutes` to seconds input**

In `internal/reports/format.go`, replace the function:

```go
func formatHoursMinutes(seconds float64) string {
	totalMinutes := int(math.Round(seconds / secondsPerMinute))
	h := totalMinutes / minutesPerHour
	m := totalMinutes % minutesPerHour

	return fmt.Sprintf("%d:%02d", h, m)
}
```

(`secondsPerMinute` already exists in `parse.go` from Task 1 — same package.)

Update the doc comments to name the unit. Replace the `FormatValue` comment's first line:

```go
// FormatValue renders an executed entry's value (seconds for time metric)
// using metric+style display rules.
```

Replace the `FormatGoal` comment:

```go
// FormatGoal renders a goal using the metric's display rules
// (time goals are seconds, rendered as H:MM; amount goals as %.2f).
```

Replace the `FormatDelta` comment's first line:

```go
// FormatDelta renders (value-goal) (seconds for time metric) using
// metric+style display rules, preserving sign. Unknown metric/style returns "".
```

- [ ] **Step 4: Run the package tests to verify they pass**

Run: `just test ./internal/reports/...`
Expected: PASS (all tests, including Task 1's parser tests)

- [ ] **Step 5: Commit**

```bash
git add internal/reports/format.go internal/reports/format_test.go
git commit -m "feat: formatHoursMinutes takes seconds"
```

---

### Task 3: Aggregation returns seconds; invoice converts at its boundary

**Files:**
- Modify: `internal/tickets/report.go` (sumExpr + doc comments)
- Modify: `internal/invoice/invoice.go`
- Modify: `internal/invoice/invoice_test.go`

- [ ] **Step 1: Update the invoice unit test to feed seconds**

In `internal/invoice/invoice_test.go`, in `TestBuildLinesCopiesTotals`, replace:

```go
	in := []tickets.TicketTotals{
		{TicketID: id, Description: "x", TimeTotal: 3.5, AmountTotal: 200.0},
	}
```

with:

```go
	in := []tickets.TicketTotals{
		{TicketID: id, Description: "x", TimeTotal: 12600, AmountTotal: 200.0},
	}
```

(12600 seconds = 3.5 hours; the assertion below it — `got[0].TimeHours != 3.5` — stays as-is.)

- [ ] **Step 2: Run the test to verify it fails**

Run: `just test -run TestBuildLinesCopiesTotals ./internal/invoice/...`
Expected: FAIL — `totals: got time=12600 amount=200 want 3.5/200.0`

- [ ] **Step 3: Convert `BuildLines` and the SQL aggregation**

In `internal/invoice/invoice.go`, add a constant near the top of the file (after the imports):

```go
const secondsPerHour = 3600
```

and in `BuildLines`, replace:

```go
		out = append(out, Line{
			TicketID:    t.TicketID,
			Description: t.Description,
			TimeHours:   t.TimeTotal,
			AmountTotal: t.AmountTotal,
		})
```

with:

```go
		out = append(out, Line{
			TicketID:    t.TicketID,
			Description: t.Description,
			TimeHours:   t.TimeTotal / secondsPerHour,
			AmountTotal: t.AmountTotal,
		})
```

In `internal/tickets/report.go`, in `timeAggCfg()`, replace:

```go
		sumExpr: "SUM(EXTRACT(EPOCH FROM (COALESCE(ended_at, NOW()) - started_at)) / 3600)",
```

with:

```go
		sumExpr: "SUM(EXTRACT(EPOCH FROM (COALESCE(ended_at, NOW()) - started_at)))",
```

Still in `internal/tickets/report.go`, find the `TicketTotals` struct definition and the `GetTotals` doc comment and state the unit. On the `GetTotals` comment, replace:

```go
// GetTotals returns aggregated time and amount totals for tickets within a date range.
```

with:

```go
// GetTotals returns aggregated time and amount totals for tickets within a
// date range. Time totals are in seconds.
```

On the `TicketTotals` struct, add ` // seconds` to the `TimeTotal` field's line if it has no comment, or extend its existing doc comment to say time totals are seconds (match whatever comment style the struct already uses).

- [ ] **Step 4: Run the affected packages' tests**

Run: `just test ./internal/invoice/... ./internal/tickets/... ./api/... ./slowmo/...`
Expected: PASS (`api/invoice_handler_test.go` and `slowmo/invoice/format_test.go` construct `Line`/proto values directly in hours, so they are unaffected)

- [ ] **Step 5: Commit**

```bash
git add internal/tickets/report.go internal/invoice/invoice.go internal/invoice/invoice_test.go
git commit -m "feat: time aggregation returns seconds; invoice converts to hours at its boundary"
```

---

### Task 4: Migration + domain doc comments

**Files:**
- Create: `internal/migrations/29_goal_seconds.up.sql`
- Create: `internal/migrations/29_goal_seconds.down.sql`
- Modify: `internal/reports/report.go` (Entry doc comment)
- Modify: `internal/reports/run.go` (ExecutedEntry doc comment)

- [ ] **Step 1: Write the migration**

Create `internal/migrations/29_goal_seconds.up.sql`:

```sql
-- Time-metric goals move from hours to seconds. Amount-metric goals are
-- untouched.
UPDATE report_entries SET goal = goal * 3600 WHERE metric = 'time';
```

Create `internal/migrations/29_goal_seconds.down.sql`:

```sql
UPDATE report_entries SET goal = goal / 3600 WHERE metric = 'time';
```

(The migrations dir is embedded via `//go:embed *.sql` — no registration needed.)

- [ ] **Step 2: Update domain doc comments to name the unit**

In `internal/reports/report.go`, replace the `Entry` doc comment:

```go
// Entry is one row in a report: ticket × metric × style × period_weeks × goal.
```

with:

```go
// Entry is one row in a report: ticket × metric × style × period_weeks × goal.
// Time-metric goals are seconds (seconds per day for "average" style).
```

In `internal/reports/run.go`, replace the `ExecutedEntry` doc comment:

```go
// ExecutedEntry is one entry's evaluated result, paired with its definition.
```

with:

```go
// ExecutedEntry is one entry's evaluated result, paired with its definition.
// Time-metric Goal and Value are seconds (seconds per day for "average" style).
```

- [ ] **Step 3: Verify everything still builds and passes**

Run: `just test`
Expected: PASS (comments and SQL files don't change behavior; this catches embed/glob mistakes)

- [ ] **Step 4: Commit**

```bash
git add internal/migrations/29_goal_seconds.up.sql internal/migrations/29_goal_seconds.down.sql internal/reports/report.go internal/reports/run.go
git commit -m "feat: migrate time-metric goals from hours to seconds"
```

---

### Task 5: CLI goal entry accepts the new formats

**Files:**
- Modify: `slowmo/cmd/report.go`
- Modify: `slowmo/cmd/report_test.go`

- [ ] **Step 1: Update the happy-path test and add a formats test**

In `slowmo/cmd/report_test.go`, `TestRunCreateReportHappyPath` currently feeds goal `"100"` for a time-metric entry and asserts `GetGoal() == 100`. Time goals are now parsed as hours → seconds. Replace the read queue line:

```go
	u.SetReadQueue("weekly", "t", "t", "4", "100", "n", "y")
```

with:

```go
	u.SetReadQueue("weekly", "t", "t", "4", "1:30", "n", "y")
```

and replace the goal assertion:

```go
	if got.GetGoal() != 100 {
		t.Errorf("goal: got %v want 100", got.GetGoal())
	}
```

with:

```go
	if got.GetGoal() != 5400 {
		t.Errorf("goal: got %v want 5400 (1:30 in seconds)", got.GetGoal())
	}
```

Then add a new test after `TestRunCreateReportHappyPath` covering retry-on-bad-input and the amount path staying numeric:

```go
func TestRunCreateReportTimeGoalRetriesBadInput(t *testing.T) {
	t.Parallel()

	ticketID := testTicketID

	fake := &fakeReportAndTicketClient{
		tickets:       []*api.Ticket{{Id: ticketID, Description: "Test ticket"}},
		createReturns: &api.Report{Name: "weekly", Entries: []*api.ReportEntry{{}}},
	}

	u := testhelper.NewReturner()
	// Goal "nope" is rejected, then "90m" is accepted.
	u.SetReadQueue("weekly", "t", "t", "4", "nope", "90m", "n", "y")
	u.SetSelect(ticketID+" - Test ticket", nil)

	if err := runCreateReport(t.Context(), fake, u, fake); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if fake.createCall == nil || len(fake.createCall.entries) != 1 {
		t.Fatalf("expected one created entry, got %+v", fake.createCall)
	}

	if got := fake.createCall.entries[0].GetGoal(); got != 5400 {
		t.Errorf("goal: got %v want 5400 (90m in seconds)", got)
	}
}

func TestRunCreateReportAmountGoalStaysNumeric(t *testing.T) {
	t.Parallel()

	ticketID := testTicketID

	fake := &fakeReportAndTicketClient{
		tickets:       []*api.Ticket{{Id: ticketID, Description: "Test ticket"}},
		createReturns: &api.Report{Name: "weekly", Entries: []*api.ReportEntry{{}}},
	}

	u := testhelper.NewReturner()
	// Metric [a]mount: goal is a plain float, "90m" would be invalid here.
	u.SetReadQueue("weekly", "a", "t", "4", "12.5", "n", "y")
	u.SetSelect(ticketID+" - Test ticket", nil)

	if err := runCreateReport(t.Context(), fake, u, fake); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if fake.createCall == nil || len(fake.createCall.entries) != 1 {
		t.Fatalf("expected one created entry, got %+v", fake.createCall)
	}

	if got := fake.createCall.entries[0].GetGoal(); got != 12.5 {
		t.Errorf("goal: got %v want 12.5", got)
	}
}
```

- [ ] **Step 2: Run the tests to verify they fail**

Run: `just test -run 'TestRunCreateReport' ./slowmo/cmd/...`
Expected: `TestRunCreateReportHappyPath` FAILS (goal parsed as 1.5? no — `strconv.ParseFloat("1:30")` fails, prompt loops, queue exhausts → error). `TestRunCreateReportTimeGoalRetriesBadInput` FAILS similarly. `TestRunCreateReportAmountGoalStaysNumeric` may already pass — that's fine; it pins current behavior.

- [ ] **Step 3: Implement `promptTimeGoal` and branch by metric**

In `slowmo/cmd/report.go`, in `promptReportEntry`, replace:

```go
	goal, err := promptFloat(u, "Goal: ")
	if err != nil {
		return nil, err
	}
```

with:

```go
	goal, err := promptGoal(u, metric)
	if err != nil {
		return nil, err
	}
```

Then add these functions after `promptFloat`:

```go
// promptGoal reads a goal for the given metric: time goals accept the
// ParseTimeGoal formats (stored as seconds), amount goals are plain floats.
func promptGoal(u ui.Interactor, metric string) (float64, error) {
	if metric == "time" {
		return promptTimeGoal(u)
	}

	return promptFloat(u, "Goal: ")
}

func promptTimeGoal(u ui.Interactor) (float64, error) {
	for {
		u.Display("Goal (e.g. 1:30, 90m, 2h, 1.5=hours): ")

		s, err := u.Read()
		if err != nil {
			if errors.Is(err, io.EOF) {
				return 0, ui.ErrSelectionCanceled
			}

			return 0, fmt.Errorf("reading goal: %w", err)
		}

		v, err := reports.ParseTimeGoal(s)
		if err != nil {
			u.Displayln("invalid goal (try 1:30, 90m, 2h, or plain hours like 1.5)")

			continue
		}

		return v, nil
	}
}
```

(`slowmo/cmd/report.go` already imports `internal/reports` for `reports.ValidateName` — no new import needed.)

- [ ] **Step 4: Run the tests to verify they pass**

Run: `just test ./slowmo/...`
Expected: PASS

- [ ] **Step 5: Lint and commit**

```bash
just lint
git add slowmo/cmd/report.go slowmo/cmd/report_test.go
git commit -m "feat: CLI time-goal entry accepts 1:30, 90m, 2h, and decimal hours"
```

---

### Task 6: MCP renders H:MM and documents seconds

**Files:**
- Modify: `internal/mcpserver/reports.go`
- Modify: `internal/mcpserver/reports_test.go`

- [ ] **Step 1: Update the format test to expect H:MM rendering**

In `internal/mcpserver/reports_test.go`, in `TestFormatRunReports`, replace the fixture and assertions:

```go
	reports := []mcpserver.ExecutedReportDTO{
		{
			Name:        "exercise",
			GeneratedAt: "2026-06-26T12:00:00Z",
			Lines: []mcpserver.ExecutedLineDTO{
				{TicketDescription: "running", Metric: "time", Style: "total", PeriodWeeks: 1, Value: 5400, Goal: 7200},
				{TicketDescription: "pushups", Metric: "amount", Style: "total", PeriodWeeks: 1, Value: 40, Goal: 100},
			},
		},
	}

	got := mcpserver.FormatRunReports(reports)
	for _, want := range []string{
		"ran 1 reports", "exercise (generated 2026-06-26T12:00:00Z)",
		"running", "value 1:30", "goal 2:00",
		"pushups", "value 40.00", "goal 100.00",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("output missing %q:\n%s", want, got)
		}
	}
```

- [ ] **Step 2: Run the test to verify it fails**

Run: `just test -run TestFormatRunReports ./internal/mcpserver/...`
Expected: FAIL — output contains `value 5400.00`, missing `value 1:30`

- [ ] **Step 3: Render through the reports format helpers**

In `internal/mcpserver/reports.go`, add the import `"git.sr.ht/~mr_mattr/slowmonster/internal/reports"` (grouped with the other `-local` imports).

`formatRunReports`'s parameter is currently named `reports`, which would shadow the new package import inside the function — rename it to `executed`. Replace the whole function:

```go
// formatRunReports renders executed reports as readable, multi-line text for
// the MCP result's Content block. Clients that surface only Content — notably
// the Claude.ai connector — read this and nothing else, so the evaluated
// values must live here, not just in the structured output.
func formatRunReports(executed []ExecutedReportDTO) string {
	if len(executed) == 0 {
		return "ran 0 reports"
	}

	var b strings.Builder
	fmt.Fprintf(&b, "ran %d reports\n", len(executed))

	for i := range executed {
		r := &executed[i]
		fmt.Fprintf(&b, "%s (generated %s)\n", r.Name, r.GeneratedAt)

		for j := range r.Lines {
			l := &r.Lines[j]
			fmt.Fprintf(&b, "  %s\t%s\t%s\t%dw\tvalue %s\tgoal %s\n",
				l.TicketDescription, l.Metric, l.Style, l.PeriodWeeks,
				reports.FormatValue(l.Metric, l.Style, l.Value), reports.FormatGoal(l.Metric, l.Goal))
		}
	}

	return strings.TrimRight(b.String(), "\n")
}
```

(`export_test.go`'s `FormatRunReports` wrapper is signature-compatible — its own parameter name may stay as-is since that file doesn't import `internal/reports`.)

Then in `formatReportDetail` replace:

```go
		fmt.Fprintf(&b, "  id %s\tticket %s\t%s\t%s\t%dw\tgoal %.2f\n",
			l.ID, l.TicketID, l.Metric, l.Style, l.PeriodWeeks, l.Goal)
```

with:

```go
		fmt.Fprintf(&b, "  id %s\tticket %s\t%s\t%s\t%dw\tgoal %s\n",
			l.ID, l.TicketID, l.Metric, l.Style, l.PeriodWeeks, reports.FormatGoal(l.Metric, l.Goal))
```

Note for the reviewer: `FormatValue` returns `""` for unknown metric/style combinations, but the server validates metric/style on every write path, so stored lines always render.

- [ ] **Step 4: Update the tool descriptions to state the unit**

Still in `internal/mcpserver/reports.go` (tool registrations around line 250), replace the `create_report` description:

```go
		Description: "Create a report. name must match ^[a-z0-9][a-z0-9-]*$. Each line: ticket_id, metric (time|amount), style (total|average), period_weeks (>0), goal.",
```

with:

```go
		Description: "Create a report. name must match ^[a-z0-9][a-z0-9-]*$. Each line: ticket_id, metric (time|amount), style (total|average), period_weeks (>0), goal. Time-metric goals are in seconds (2 hours → 7200); amount goals are plain quantities.",
```

Replace the `add_report_line` description:

```go
		Description: "Append a line to an existing report. metric (time|amount), style (total|average), period_weeks (>0).",
```

with:

```go
		Description: "Append a line to an existing report. metric (time|amount), style (total|average), period_weeks (>0). Time-metric goals are in seconds (2 hours → 7200); amount goals are plain quantities.",
```

Replace the `update_report_line` description:

```go
		Description: "Partial update of a report line by id. Only provided fields change.",
```

with:

```go
		Description: "Partial update of a report line by id. Only provided fields change. Time-metric goals are in seconds (2 hours → 7200).",
```

- [ ] **Step 5: Run the package tests to verify they pass**

Run: `just test ./internal/mcpserver/...`
Expected: PASS

- [ ] **Step 6: Lint and commit**

```bash
just lint
git add internal/mcpserver/reports.go internal/mcpserver/reports_test.go
git commit -m "feat: MCP report output renders H:MM; tool docs state seconds unit"
```

---

### Task 7: Proto comments

**Files:**
- Modify: `api/report.proto`
- Regenerate: `api/report.pb.go` (via `just generate` — never edit by hand)

- [ ] **Step 1: Document the unit on the proto fields**

In `api/report.proto`:

In `message ReportEntry`, replace:

```proto
  double goal = 6;
```

with:

```proto
  double goal = 6;  // seconds for time metric (per day when style=average); plain quantity for amount
```

In `message UpdateReportEntryRequest`, replace:

```proto
  optional double goal = 6;
```

with:

```proto
  optional double goal = 6;  // seconds for time metric; plain quantity for amount
```

In `message ExecutedEntry`, replace:

```proto
  double goal = 6;
  double value = 7;
```

with:

```proto
  double goal = 6;   // seconds for time metric; plain quantity for amount
  double value = 7;  // same unit as goal
```

- [ ] **Step 2: Regenerate and verify**

Run: `just generate && just test`
Expected: regeneration succeeds; all tests PASS. `git diff --stat` should show only comment-level changes in `api/report.pb.go` (no field/type changes).

- [ ] **Step 3: Commit**

```bash
git add api/report.proto api/report.pb.go
git commit -m "docs: state seconds semantics on report goal/value proto fields"
```

---

### Task 8: Full verification

**Files:** none (verification only)

- [ ] **Step 1: Full unit suite + lint**

Run: `just test && just lint`
Expected: PASS / no findings

- [ ] **Step 2: Integration tests (requires local Postgres)**

Run: `just dev` in a separate terminal (or confirm the dev stack is already up), wait for it to be healthy, then:

Run: `just test-integration`
Expected: PASS — this exercises migration 29 (golang-migrate applies it on dev startup) and the seconds-valued goal path through create → run (`internal/reports/report_admin_integration_test.go`, `internal/mcpserver/integration_test.go`).

If no Postgres is available, note it in the final report instead of skipping silently.

- [ ] **Step 3: Commit anything outstanding**

```bash
git status
```

Expected: clean tree (all work committed in Tasks 1–7). If not, investigate why before committing.

---

## Deployment notes (not part of this plan's execution)

Wire semantics for `goal`/`value` change without a proto change, so old clients disagree by 3600×. After merging:

1. `just deploy <staging|prod>` — runs migration then restarts the server in one step.
2. Immediately reinstall the CLI: `just install`.
3. MCP clients need no action beyond the updated tool descriptions.
