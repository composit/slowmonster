# Web UI: Reports section and priority pages — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add a `Reports` section (index + detail) and per-priority-level pages to the web UI, both linking to ticket detail pages.

**Architecture:** Two new per-domain handler files (`handlers_reports.go`, `handlers_priorities.go`) under `web/`, sharing the existing `handlers` struct. Three additive helpers in `internal/` (`reports.GetByName`, `reports.RunOne`, `tickets.GetAncestorsForMany`) plus a public rename of `ticketEffectivePriority` → `EffectivePriority`. The Markdown report cell formatters move from `slowmo/reports/markdown.go` to a new `internal/reports/format.go` so the HTML report template and the Markdown renderer share one source of truth.

**Tech Stack:** Go 1.x, `html/template`, HTMX, `pgx/v5` (recursive CTE for batch ancestor lookup), `github.com/google/uuid`.

**Spec:** `docs/superpowers/specs/2026-05-05-web-reports-and-priorities-design.md`

**Testing posture:** Mirrors recent plans in this codebase. Pure functions get table-driven unit tests (`internal/reports/format.go`, `EffectivePriority`, the new sort comparator, the new bucket helper). DB-touching helpers and HTTP handlers are verified by `go build`, `go tool golangci-lint`, and `go tool nilaway`; manual smoke test via `just dev` confirms end-to-end behavior. No integration-test infrastructure is added by this plan.

---

## File Structure

**New files:**
- `internal/reports/format.go` — shared cell formatters.
- `internal/reports/format_test.go` — unit tests for formatters.
- `web/handlers_reports.go` — `reportsIndex`, `reportDetail`.
- `web/handlers_priorities.go` — `prioritiesIndex`, `priorityPage`, plus the pure helpers `bucketByPriority` and `sortPriorityRows`.
- `web/handlers_priorities_test.go` — unit tests for the pure helpers.
- `web/templates/reports_list_page.html`
- `web/templates/report_detail.html`
- `web/templates/priorities_list_page.html`
- `web/templates/priority_page.html`

**Modified files:**
- `internal/reports/run.go` — add public `RunOne`.
- `internal/reports/report.go` — add `GetByName`.
- `internal/tickets/sort.go` — rename `ticketEffectivePriority` → `EffectivePriority`.
- `internal/tickets/sort_test.go` (created if absent) — direct unit tests for `EffectivePriority`.
- `internal/tickets/ticket.go` — add `GetAncestorsForMany`.
- `slowmo/reports/markdown.go` — delegate cell rendering to `internal/reports/format.go`.
- `web/handlers.go` — extend `pageData` with reports/priorities fields.
- `web/funcs.go` — register the new template funcs (`formatValue`, `formatGoal`, `formatPercent`, `formatDelta`).
- `web/server.go` — register the four new routes.
- `web/templates/layout.html` — insert `Reports` and `Priorities` nav links.

---

## Task 1: Extract report cell formatters into `internal/reports/format.go`

**Files:**
- Create: `internal/reports/format.go`
- Create: `internal/reports/format_test.go`

This creates the package-level formatters that both the existing Markdown renderer and the new HTML template will share. Formatters are pure — fully unit-testable.

- [ ] **Step 1: Write the failing tests**

Create `internal/reports/format_test.go` with:

```go
package reports_test

import (
	"math"
	"testing"

	"git.sr.ht/~mr_mattr/slowmonster/internal/reports"
)

func TestFormatValue(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name   string
		metric string
		style  string
		value  float64
		want   string
	}{
		{"time total hours+minutes", "time", "total", 1.5, "1:30"},
		{"time average per day", "time", "average", 0.25, "0:15/day"},
		{"amount total two-decimal", "amount", "total", 12.5, "12.50"},
		{"amount average per day", "amount", "average", 1.25, "1.25/day"},
		{"unknown metric returns empty", "calories", "total", 99, ""},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()

			got := reports.FormatValue(c.metric, c.style, c.value)
			if got != c.want {
				t.Errorf("FormatValue(%q,%q,%v) = %q, want %q", c.metric, c.style, c.value, got, c.want)
			}
		})
	}
}

func TestFormatGoal(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name   string
		metric string
		goal   float64
		want   string
	}{
		{"time renders hours+minutes", "time", 2.5, "2:30"},
		{"amount renders two-decimal", "amount", 7.0, "7.00"},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()

			got := reports.FormatGoal(c.metric, c.goal)
			if got != c.want {
				t.Errorf("FormatGoal(%q,%v) = %q, want %q", c.metric, c.goal, got, c.want)
			}
		})
	}
}

func TestPercent(t *testing.T) {
	t.Parallel()

	if got := reports.Percent(50, 100); math.Abs(got-50.0) > 1e-9 {
		t.Errorf("Percent(50,100) = %v, want 50", got)
	}

	if got := reports.Percent(7, 0); !math.IsInf(got, 1) {
		t.Errorf("Percent with goal=0 should be +Inf, got %v", got)
	}
}

func TestFormatPercent(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name  string
		value float64
		goal  float64
		want  string
	}{
		{"half", 50, 100, "50.0%"},
		{"goal zero returns empty", 7, 0, ""},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()

			got := reports.FormatPercent(c.value, c.goal)
			if got != c.want {
				t.Errorf("FormatPercent(%v,%v) = %q, want %q", c.value, c.goal, got, c.want)
			}
		})
	}
}

func TestFormatDelta(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name   string
		metric string
		style  string
		value  float64
		goal   float64
		want   string
	}{
		{"time total positive", "time", "total", 2.5, 2.0, "0:30"},
		{"time total negative", "time", "total", 1.0, 2.0, "-1:00"},
		{"time average per-day", "time", "average", 0.5, 0.25, "0:15/day"},
		{"amount total positive", "amount", "total", 12.0, 10.0, "2.00"},
		{"amount total negative", "amount", "total", 5.0, 10.0, "-5.00"},
		{"amount average per-day", "amount", "average", 1.5, 1.0, "0.50/day"},
		{"unknown metric returns empty", "calories", "total", 1, 0, ""},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()

			got := reports.FormatDelta(c.metric, c.style, c.value, c.goal)
			if got != c.want {
				t.Errorf("FormatDelta(%q,%q,%v,%v) = %q, want %q", c.metric, c.style, c.value, c.goal, got, c.want)
			}
		})
	}
}
```

- [ ] **Step 2: Run the tests and confirm they fail**

Run: `go test ./internal/reports/...`
Expected: build failure or `undefined: reports.FormatValue` etc.

- [ ] **Step 3: Create the formatter file**

Create `internal/reports/format.go`:

```go
package reports

import (
	"fmt"
	"math"
)

const minutesPerHour = 60

// FormatValue renders an executed entry's value using metric+style display rules.
// time/total → "H:MM", time/average → "H:MM/day",
// amount/total → "%.2f",  amount/average → "%.2f/day".
// Unknown metric/style combinations return "".
func FormatValue(metric, style string, value float64) string {
	switch {
	case metric == "time" && style == "total":
		return formatHoursMinutes(value)
	case metric == "time" && style == "average":
		return formatHoursMinutes(value) + "/day"
	case metric == "amount" && style == "total":
		return fmt.Sprintf("%.2f", value)
	case metric == "amount" && style == "average":
		return fmt.Sprintf("%.2f/day", value)
	}

	return ""
}

// FormatGoal renders a goal using the metric's display rules
// (time goals as H:MM, amount goals as %.2f).
func FormatGoal(metric string, goal float64) string {
	if metric == "time" {
		return formatHoursMinutes(goal)
	}

	return fmt.Sprintf("%.2f", goal)
}

// Percent returns value / goal * 100, or +Inf if goal is zero. Used both for
// presentation (FormatPercent) and for sort ordering on the report tables.
func Percent(value, goal float64) float64 {
	if goal == 0 {
		return math.Inf(1)
	}

	return value / goal * 100
}

// FormatPercent renders Percent as "X.X%". Returns "" when goal is zero.
func FormatPercent(value, goal float64) string {
	if goal == 0 {
		return ""
	}

	return fmt.Sprintf("%.1f%%", Percent(value, goal))
}

// FormatDelta renders (value-goal) using metric+style display rules,
// preserving sign. Unknown metric/style returns "".
func FormatDelta(metric, style string, value, goal float64) string {
	delta := value - goal

	sign := ""
	if delta < 0 {
		sign = "-"
		delta = -delta
	}

	switch {
	case metric == "time" && style == "total":
		return sign + formatHoursMinutes(delta)
	case metric == "time" && style == "average":
		return sign + formatHoursMinutes(delta) + "/day"
	case metric == "amount" && style == "total":
		return fmt.Sprintf("%s%.2f", sign, delta)
	case metric == "amount" && style == "average":
		return fmt.Sprintf("%s%.2f/day", sign, delta)
	}

	return ""
}

func formatHoursMinutes(hours float64) string {
	totalMinutes := int(math.Round(hours * minutesPerHour))
	h := totalMinutes / minutesPerHour
	m := totalMinutes % minutesPerHour

	return fmt.Sprintf("%d:%02d", h, m)
}
```

- [ ] **Step 4: Run the tests and confirm they pass**

Run: `go test ./internal/reports/...`
Expected: PASS for the new tests; existing tests still pass.

- [ ] **Step 5: Lint**

Run: `just lint`
Expected: clean (or only pre-existing warnings unrelated to this change).

- [ ] **Step 6: Commit**

```bash
git add internal/reports/format.go internal/reports/format_test.go
git -c include.path=$HOME/.config/codetyper/gitconfig commit -m "feat(reports): extract cell formatters to shared package"
```

---

## Task 2: Make `slowmo/reports/markdown.go` use the shared formatters

**Files:**
- Modify: `slowmo/reports/markdown.go`

This collapses the duplicated cell-rendering logic, removing six private helpers in favor of the shared package functions.

- [ ] **Step 1: Read the file**

Run: `Read slowmo/reports/markdown.go`

Confirm the helpers to remove: `valueCell`, `goalCell`, `percentCell`, `percent`, `deltaCell`, `formatHoursMinutes` (lines ~67-136).

- [ ] **Step 2: Replace the file**

Use the Write tool to replace `slowmo/reports/markdown.go` with:

```go
// Package reports renders report data for the slowmo CLI.
package reports

import (
	"bytes"
	"fmt"
	"sort"
	"strings"
	"time"

	"git.sr.ht/~mr_mattr/slowmonster/api"
	"git.sr.ht/~mr_mattr/slowmonster/internal/reports"
)

const shortIDLen = 8

// RenderMarkdown converts an ExecutedReport into a Markdown document.
func RenderMarkdown(r *api.ExecutedReport, loc *time.Location) []byte {
	var b bytes.Buffer

	fmt.Fprintf(&b, "# %s\n\n", r.GetName())

	generated := time.Unix(0, r.GetGeneratedAt()).In(loc)
	fmt.Fprintf(&b, "_Generated %s_\n\n", generated.Format(time.RFC3339))

	fmt.Fprintln(&b, "| Ticket | Metric | Style | Weeks | Value | Goal | % | Δ |")
	fmt.Fprintln(&b, "|--------|--------|-------|-------|-------|------|---|---|")

	entries := append([]*api.ExecutedEntry(nil), r.GetEntries()...)
	sort.SliceStable(entries, func(i, j int) bool {
		return reports.Percent(entries[i].GetValue(), entries[i].GetGoal()) <
			reports.Percent(entries[j].GetValue(), entries[j].GetGoal())
	})

	for _, e := range entries {
		fmt.Fprintf(&b, "| %s | %s | %s | %d | %s | %s | %s | %s |\n",
			ticketCell(e),
			e.GetMetric(),
			e.GetStyle(),
			e.GetPeriodWeeks(),
			reports.FormatValue(e.GetMetric(), e.GetStyle(), e.GetValue()),
			reports.FormatGoal(e.GetMetric(), e.GetGoal()),
			reports.FormatPercent(e.GetValue(), e.GetGoal()),
			reports.FormatDelta(e.GetMetric(), e.GetStyle(), e.GetValue(), e.GetGoal()),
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
```

- [ ] **Step 3: Run the existing markdown tests**

Run: `go test ./slowmo/reports/...`
Expected: all existing tests still pass.

- [ ] **Step 4: Lint**

Run: `just lint`
Expected: clean.

- [ ] **Step 5: Commit**

```bash
git add slowmo/reports/markdown.go
git -c include.path=$HOME/.config/codetyper/gitconfig commit -m "refactor(reports): delegate markdown cell rendering to internal/reports"
```

---

## Task 3: Export `EffectivePriority` from `internal/tickets/sort.go`

**Files:**
- Modify: `internal/tickets/sort.go`
- Create: `internal/tickets/sort_test.go`

The web priorities handler needs to call this from outside the package. The rename has one in-package caller (`SortForDisplay`) which is updated in the same commit.

- [ ] **Step 1: Write the failing tests**

Create `internal/tickets/sort_test.go`:

```go
package tickets_test

import (
	"testing"
	"time"

	"git.sr.ht/~mr_mattr/slowmonster/internal/tickets"
)

func TestEffectivePriority(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 5, 5, 12, 0, 0, 0, time.UTC)
	oneWeek := now.Add(7 * 24 * time.Hour)

	soon := now.Add(2 * 24 * time.Hour)
	farFuture := now.Add(30 * 24 * time.Hour)
	past := now.Add(-1 * time.Hour)
	future := now.Add(1 * time.Hour)

	int64p := func(n int64) *int64 { return &n }

	cases := []struct {
		name        string
		ticket      tickets.Ticket
		wantLevel   int64
		wantHas     bool
	}{
		{
			name:      "explicit P1",
			ticket:    tickets.Ticket{Priority: int64p(1)},
			wantLevel: 1,
			wantHas:   true,
		},
		{
			name:      "due within a week becomes P1",
			ticket:    tickets.Ticket{DueDate: &soon},
			wantLevel: 1,
			wantHas:   true,
		},
		{
			name:      "due far future is not P1 alone",
			ticket:    tickets.Ticket{DueDate: &farFuture},
			wantLevel: 0,
			wantHas:   false,
		},
		{
			name:      "explicit P2",
			ticket:    tickets.Ticket{Priority: int64p(2)},
			wantLevel: 2,
			wantHas:   true,
		},
		{
			name:      "start_time in the past becomes P2",
			ticket:    tickets.Ticket{StartTime: &past},
			wantLevel: 2,
			wantHas:   true,
		},
		{
			name:      "start_time in the future does not promote",
			ticket:    tickets.Ticket{StartTime: &future},
			wantLevel: 0,
			wantHas:   false,
		},
		{
			name:      "explicit P3",
			ticket:    tickets.Ticket{Priority: int64p(3)},
			wantLevel: 3,
			wantHas:   true,
		},
		{
			name:      "explicit P5",
			ticket:    tickets.Ticket{Priority: int64p(5)},
			wantLevel: 5,
			wantHas:   true,
		},
		{
			name:      "no priority signals returns hasPriority=false",
			ticket:    tickets.Ticket{},
			wantLevel: 0,
			wantHas:   false,
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()

			gotLevel, gotHas := tickets.EffectivePriority(&c.ticket, now, oneWeek)

			if gotLevel != c.wantLevel || gotHas != c.wantHas {
				t.Errorf("EffectivePriority = (%d,%v), want (%d,%v)",
					gotLevel, gotHas, c.wantLevel, c.wantHas)
			}
		})
	}
}
```

- [ ] **Step 2: Run the tests and confirm they fail**

Run: `go test ./internal/tickets/...`
Expected: build failure: `undefined: tickets.EffectivePriority`.

- [ ] **Step 3: Rename in `internal/tickets/sort.go`**

Use Edit tool. Replace this block (around lines 14-39):

```go
	sort.SliceStable(tix, func(i, j int) bool {
		pi, hi := ticketEffectivePriority(&tix[i], now, oneWeek)
		pj, hj := ticketEffectivePriority(&tix[j], now, oneWeek)
```

with:

```go
	sort.SliceStable(tix, func(i, j int) bool {
		pi, hi := EffectivePriority(&tix[i], now, oneWeek)
		pj, hj := EffectivePriority(&tix[j], now, oneWeek)
```

Then replace the function declaration (around line 42-48):

```go
// ticketEffectivePriority computes the display priority for an internal ticket,
// mirroring the groupTickets logic from the CLI reorder session:
//   - Priority 1: explicit priority=1 or due within 7 days
//   - Priority 2: explicit priority=2 or start_time <= now
//   - Priority N (N>=3): explicit priority=N
//   - Unprioritized: everything else (hasPriority=false)
func ticketEffectivePriority(t *Ticket, now, oneWeek time.Time) (priority int64, hasPriority bool) {
```

with:

```go
// EffectivePriority computes the display priority for a ticket, mirroring the
// groupTickets logic from the CLI reorder session:
//   - Priority 1: explicit priority=1 or due within 7 days
//   - Priority 2: explicit priority=2 or start_time <= now
//   - Priority N (N>=3): explicit priority=N
//   - Unprioritized: everything else (hasPriority=false)
func EffectivePriority(t *Ticket, now, oneWeek time.Time) (priority int64, hasPriority bool) {
```

- [ ] **Step 4: Run all tests**

Run: `just test`
Expected: PASS for the new test; pre-existing tests in the package still pass.

- [ ] **Step 5: Lint**

Run: `just lint`
Expected: clean.

- [ ] **Step 6: Commit**

```bash
git add internal/tickets/sort.go internal/tickets/sort_test.go
git -c include.path=$HOME/.config/codetyper/gitconfig commit -m "refactor(tickets): export EffectivePriority"
```

---

## Task 4: Add `reports.GetByName`

**Files:**
- Modify: `internal/reports/report.go`

Single-row lookup, scoped to user, with entries loaded.

- [ ] **Step 1: Read the file**

Run: `Read internal/reports/report.go`
Locate `entriesForReport` (around line 154) — the new function goes immediately above it.

- [ ] **Step 2: Add `GetByName` after `List`**

Use Edit. The existing `List` function ends with `return reports, nil` followed by a blank line and `func entriesForReport(...)`. Insert the new function between them.

Existing block:

```go
	return reports, nil
}

func entriesForReport(ctx context.Context, reportID uuid.UUID) ([]Entry, error) {
```

Replace with:

```go
	return reports, nil
}

// GetByName returns one report by name for the given user, with entries
// loaded and sorted by order. Returns ErrNotFound if no row matches.
func GetByName(ctx context.Context, userID uuid.UUID, name string) (*Report, error) {
	rows, err := database.Pool.Query(ctx,
		`SELECT id, user_id, name, created_at, updated_at
		FROM reports WHERE user_id = @user_id AND name = @name`,
		pgx.NamedArgs{"user_id": userID, "name": name})
	if err != nil {
		return nil, fmt.Errorf("fetching report by name: %w", err)
	}

	r, err := pgx.CollectOneRow(rows, pgx.RowToStructByName[Report])
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, fmt.Errorf("%w: %q", ErrNotFound, name)
		}

		return nil, fmt.Errorf("collecting report row: %w", err)
	}

	entries, err := entriesForReport(ctx, r.ID)
	if err != nil {
		return nil, err
	}

	r.Entries = entries

	return &r, nil
}

func entriesForReport(ctx context.Context, reportID uuid.UUID) ([]Entry, error) {
```

- [ ] **Step 3: Build to confirm it compiles**

Run: `go build ./...`
Expected: clean.

- [ ] **Step 4: Lint**

Run: `just lint`
Expected: clean.

- [ ] **Step 5: Commit**

```bash
git add internal/reports/report.go
git -c include.path=$HOME/.config/codetyper/gitconfig commit -m "feat(reports): add GetByName helper"
```

---

## Task 5: Add `reports.RunOne`

**Files:**
- Modify: `internal/reports/run.go`

Public entry point that runs a single definition; internally delegates to the existing private `runOne`.

- [ ] **Step 1: Read the file**

Run: `Read internal/reports/run.go`
Confirm the existing private `runOne(ctx, userID, def, now)` signature (around line 79).

- [ ] **Step 2: Add `RunOne` between `RunAll` and `runOne`**

Use Edit. The existing block (around lines 76-79):

```go
	return out, nil
}

func runOne(ctx context.Context, userID uuid.UUID, def *Report, now time.Time) (Executed, error) {
```

Replace with:

```go
	return out, nil
}

// RunOne executes a single report definition at the current wall-clock time.
// Use this when the caller already has the *Report (e.g., from GetByName) and
// only needs one Executed result.
func RunOne(ctx context.Context, userID uuid.UUID, def *Report) (Executed, error) {
	return runOne(ctx, userID, def, time.Now().UTC())
}

func runOne(ctx context.Context, userID uuid.UUID, def *Report, now time.Time) (Executed, error) {
```

- [ ] **Step 3: Build**

Run: `go build ./...`
Expected: clean.

- [ ] **Step 4: Lint**

Run: `just lint`
Expected: clean.

- [ ] **Step 5: Commit**

```bash
git add internal/reports/run.go
git -c include.path=$HOME/.config/codetyper/gitconfig commit -m "feat(reports): add RunOne for single-definition execution"
```

---

## Task 6: Add `tickets.GetAncestorsForMany`

**Files:**
- Modify: `internal/tickets/ticket.go`

Batch ancestor lookup keyed by leaf ticket ID. One recursive CTE, one round trip to the DB.

- [ ] **Step 1: Read the file**

Run: `Read internal/tickets/ticket.go`
Locate the existing `GetAncestors` function (around line 114) — the new function goes directly below it.

- [ ] **Step 2: Add `GetAncestorsForMany` after `GetAncestors`**

Use Edit. The new function appends to the file or sits immediately after the closing `}` of `GetAncestors`. Read the precise lines around the end of `GetAncestors` to find a unique anchor; in the current revision the function ends a few lines before `func CreateTicket`.

The existing block ending `GetAncestors` (around lines 138-141):

```go
	return ancestors, nil
}

// CreateTicket inserts a ticket into the database for a given user.
```

Replace with:

```go
	return ancestors, nil
}

// GetAncestorsForMany returns the ancestor chain for each leaf ticket ID,
// scoped to userID. Each value slice is ordered immediate-parent-first →
// root-last (matching GetAncestors). Tickets with no parent get an empty
// slice. Empty input returns an empty map.
//
// Implementation: one recursive CTE walks parent_id upward from each leaf,
// tagging rows with the originating leaf so the caller can demultiplex.
func GetAncestorsForMany(ctx context.Context, userID uuid.UUID, ticketIDs []uuid.UUID) (map[uuid.UUID][]Ticket, error) {
	out := make(map[uuid.UUID][]Ticket, len(ticketIDs))

	if len(ticketIDs) == 0 {
		return out, nil
	}

	for _, id := range ticketIDs {
		out[id] = nil
	}

	rows, err := database.Pool.Query(ctx,
		`WITH RECURSIVE walk AS (
			SELECT t.id AS leaf_id,
			       p.id, p.user_id, p.description, p.notes, p.closed_at, p.completed_at,
			       p.days_in_week, p.priority, p."order", p.parent_id, p.start_time, p.due_date,
			       p.recurrence_count, p.recurrence_unit, p.start_time_anchor, p.due_date_anchor,
			       p.created_at, p.updated_at,
			       1 AS depth
			FROM tickets t
			JOIN tickets p ON p.id = t.parent_id AND p.user_id = @user_id
			WHERE t.id = ANY(@ids) AND t.user_id = @user_id
			UNION ALL
			SELECT w.leaf_id,
			       p.id, p.user_id, p.description, p.notes, p.closed_at, p.completed_at,
			       p.days_in_week, p.priority, p."order", p.parent_id, p.start_time, p.due_date,
			       p.recurrence_count, p.recurrence_unit, p.start_time_anchor, p.due_date_anchor,
			       p.created_at, p.updated_at,
			       w.depth + 1
			FROM walk w
			JOIN tickets p ON p.id = w.parent_id AND p.user_id = @user_id
		)
		SELECT leaf_id, id, user_id, description, notes, closed_at, completed_at,
		       days_in_week, priority, "order", parent_id, start_time, due_date,
		       recurrence_count, recurrence_unit, start_time_anchor, due_date_anchor,
		       created_at, updated_at, depth
		FROM walk
		ORDER BY leaf_id, depth ASC`,
		pgx.NamedArgs{"user_id": userID, "ids": ticketIDs})
	if err != nil {
		return nil, fmt.Errorf("fetching ancestors for many: %w", err)
	}

	defer rows.Close()

	for rows.Next() {
		var (
			leafID uuid.UUID
			t      Ticket
			depth  int
		)

		if err := rows.Scan(
			&leafID,
			&t.ID, &t.UserID, &t.Description, &t.Notes, &t.ClosedAt, &t.CompletedAt,
			&t.DaysInWeek, &t.Priority, &t.Order, &t.ParentID, &t.StartTime, &t.DueDate,
			&t.RecurrenceCount, &t.RecurrenceUnit, &t.StartTimeAnchor, &t.DueDateAnchor,
			&t.CreatedAt, &t.UpdatedAt,
			&depth,
		); err != nil {
			return nil, fmt.Errorf("scanning ancestor row: %w", err)
		}

		out[leafID] = append(out[leafID], t)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating ancestor rows: %w", err)
	}

	return out, nil
}

// CreateTicket inserts a ticket into the database for a given user.
```

- [ ] **Step 3: Build**

Run: `go build ./...`
Expected: clean.

- [ ] **Step 4: Lint**

Run: `just lint`
Expected: clean.

- [ ] **Step 5: Commit**

```bash
git add internal/tickets/ticket.go
git -c include.path=$HOME/.config/codetyper/gitconfig commit -m "feat(tickets): add GetAncestorsForMany batch lookup"
```

---

## Task 7: Extend `pageData` and register template formatters

**Files:**
- Modify: `web/handlers.go`
- Modify: `web/funcs.go`

Adds the new `pageData` fields used by reports/priorities templates and wires the shared formatters into the template func map. New fields are zero-valued on existing renders, which is harmless.

- [ ] **Step 1: Read `web/handlers.go` for context**

Run: `Read web/handlers.go` (focus on lines 32-48 where `pageData` is defined).

- [ ] **Step 2: Add imports and types in `web/handlers.go`**

Use Edit. The current import block contains tickets and timezones; add `reports`. Replace:

```go
	"git.sr.ht/~mr_mattr/slowmonster/internal/auth"
	"git.sr.ht/~mr_mattr/slowmonster/internal/keys"
	"git.sr.ht/~mr_mattr/slowmonster/internal/tickets"
	"git.sr.ht/~mr_mattr/slowmonster/internal/timezones"
)
```

with:

```go
	"git.sr.ht/~mr_mattr/slowmonster/internal/auth"
	"git.sr.ht/~mr_mattr/slowmonster/internal/keys"
	"git.sr.ht/~mr_mattr/slowmonster/internal/reports"
	"git.sr.ht/~mr_mattr/slowmonster/internal/tickets"
	"git.sr.ht/~mr_mattr/slowmonster/internal/timezones"
)
```

- [ ] **Step 3: Extend `pageData` with the reports fields only**

Replace the existing `pageData` struct:

```go
type pageData struct {
	Title         string
	Ticket        *tickets.Ticket
	Tickets       []tickets.Ticket
	Times         []tickets.Time
	Amounts       []tickets.Amount
	Time          *tickets.Time
	Amount        *tickets.Amount
	Breadcrumbs   []tickets.Ticket
	ParentID      string
	RunningTime   *tickets.Time
	RunningTimers []tickets.Time
	Error         string
	TimezoneName  string
	TimezoneIsSet bool
	IANAZones     []string
}
```

with:

```go
type pageData struct {
	Title         string
	Ticket        *tickets.Ticket
	Tickets       []tickets.Ticket
	Times         []tickets.Time
	Amounts       []tickets.Amount
	Time          *tickets.Time
	Amount        *tickets.Amount
	Breadcrumbs   []tickets.Ticket
	ParentID      string
	RunningTime   *tickets.Time
	RunningTimers []tickets.Time
	Error         string
	TimezoneName  string
	TimezoneIsSet bool
	IANAZones     []string

	Reports  []reports.Report
	Report   *reports.Report
	Executed *reports.Executed
}
```

The priority-related fields are added later, in Task 9, alongside the types they reference. Splitting it this way keeps every commit at a buildable state.

- [ ] **Step 4: Register format funcs in `web/funcs.go`**

Use Edit. Replace this block in `templateFuncs`:

```go
		"isOpen": func(t *time.Time) bool {
			return t == nil
		},
	}
}
```

with:

```go
		"isOpen": func(t *time.Time) bool {
			return t == nil
		},
		"formatValue":   reports.FormatValue,
		"formatGoal":    reports.FormatGoal,
		"formatPercent": reports.FormatPercent,
		"formatDelta":   reports.FormatDelta,
	}
}
```

Then update the imports in `web/funcs.go` (currently just `html/template` and `time`):

```go
import (
	"html/template"
	"time"
)
```

with:

```go
import (
	"html/template"
	"time"

	"git.sr.ht/~mr_mattr/slowmonster/internal/reports"
)
```

- [ ] **Step 5: Build**

Run: `go build ./...`
Expected: clean. (`reports` is now imported but only the new `Reports`, `Report`, `Executed` fields use it; pageData defaults are zero-valued so existing callers compile unchanged.)

- [ ] **Step 6: Lint**

Run: `just lint`
Expected: clean.

- [ ] **Step 7: Skip the commit**

Hold the commit until Task 8 lands. The added `pageData` fields are not consumed by any template yet; lint may flag dead struct fields if run as a separate commit. Bundling Task 7 + Task 8 keeps the commit semantically meaningful ("add reports section").

---

## Task 8: Add reports handlers + templates

**Files:**
- Create: `web/handlers_reports.go`
- Create: `web/templates/reports_list_page.html`
- Create: `web/templates/report_detail.html`

- [ ] **Step 1: Create `web/handlers_reports.go`**

```go
package web

import (
	"errors"
	"net/http"
	"strings"

	"git.sr.ht/~mr_mattr/slowmonster/internal/reports"
)

// reportsIndex renders the index of all report definitions for the user.
func (h *handlers) reportsIndex(w http.ResponseWriter, r *http.Request) {
	userID := userIDFromRequest(r)

	defs, err := reports.List(r.Context(), userID)
	if err != nil {
		h.serverError(w, "loading reports", err)
		return
	}

	h.render(w, r, "reports_list_page.html", pageData{
		Title:   "Reports",
		Reports: defs,
	})
}

// reportDetail runs one report and renders its result table.
func (h *handlers) reportDetail(w http.ResponseWriter, r *http.Request) {
	userID := userIDFromRequest(r)

	name := strings.TrimSpace(r.PathValue("name"))
	if name == "" {
		http.NotFound(w, r)
		return
	}

	def, err := reports.GetByName(r.Context(), userID, name)
	if err != nil {
		if errors.Is(err, reports.ErrNotFound) {
			http.NotFound(w, r)
			return
		}

		h.serverError(w, "loading report", err)

		return
	}

	executed, err := reports.RunOne(r.Context(), userID, def)
	if err != nil {
		h.serverError(w, "running report", err)
		return
	}

	h.render(w, r, "report_detail.html", pageData{
		Title:    def.Name,
		Report:   def,
		Executed: &executed,
	})
}
```

- [ ] **Step 2: Create `web/templates/reports_list_page.html`**

```html
{{define "reports_list_page.html"}}
<!DOCTYPE html>
<html lang="en">
<head>
  {{template "head"}}
  <title>Reports - slowmonster</title>
</head>
<body>
  {{template "nav"}}
  <main>
    {{template "running_banner" .}}
    <div class="page-header">
      <h1>Reports</h1>
    </div>
    {{if .Reports}}
    <ul class="reports-list">
      {{range .Reports}}
      <li>
        <a href="/reports/{{.Name}}" hx-get="/reports/{{.Name}}" hx-target="main" hx-push-url="true">{{.Name}}</a>
        <span class="muted">({{len .Entries}} entries)</span>
      </li>
      {{end}}
    </ul>
    {{else}}
    <p class="empty">No reports defined.</p>
    {{end}}
  </main>
  {{template "footer" .}}
</body>
</html>
{{end}}
```

- [ ] **Step 3: Create `web/templates/report_detail.html`**

The `Executed.GeneratedAt` value is a `time.Time` (not `*time.Time`), so the existing `formatDateTime` (which takes `*time.Time`) needs an address-of. Define a small inline helper or pass `&.Executed.GeneratedAt` — Go templates support `&`. The simplest path is to render via the `with` block taking the address.

```html
{{define "report_detail.html"}}
<!DOCTYPE html>
<html lang="en">
<head>
  {{template "head"}}
  <title>{{.Title}} - slowmonster</title>
</head>
<body>
  {{template "nav"}}
  <main>
    {{template "running_banner" .}}
    <div class="page-header">
      <h1>{{.Report.Name}}</h1>
    </div>
    {{with .Executed}}
    <p class="muted">Generated {{formatDateTime .GeneratedAtPtr}}</p>
    <table class="report-table">
      <thead>
        <tr>
          <th>Ticket</th>
          <th>Metric</th>
          <th>Style</th>
          <th>Weeks</th>
          <th>Value</th>
          <th>Goal</th>
          <th>%</th>
          <th>Δ</th>
        </tr>
      </thead>
      <tbody>
        {{range .EntriesByPercent}}
        <tr>
          <td><a href="/tickets/{{.TicketID}}" hx-get="/tickets/{{.TicketID}}" hx-target="main" hx-push-url="true">{{.TicketDescription}}</a></td>
          <td>{{.Metric}}</td>
          <td>{{.Style}}</td>
          <td>{{.PeriodWeeks}}</td>
          <td>{{formatValue .Metric .Style .Value}}</td>
          <td>{{formatGoal .Metric .Goal}}</td>
          <td>{{formatPercent .Value .Goal}}</td>
          <td>{{formatDelta .Metric .Style .Value .Goal}}</td>
        </tr>
        {{end}}
      </tbody>
    </table>
    {{end}}
  </main>
  {{template "footer" .}}
</body>
</html>
{{end}}
```

The template references two helper accessors that need to exist on `reports.Executed`:
- `GeneratedAtPtr() *time.Time` — `formatDateTime` requires a pointer.
- `EntriesByPercent() []*ExecutedEntry` — sorted clone of `Entries` by ascending percent (matching the Markdown renderer).

- [ ] **Step 4: Add the helpers in `internal/reports/run.go`**

Use Edit. Add at the bottom of the file:

```go

// GeneratedAtPtr returns a pointer to the report's generation time. Templates
// using `formatDateTime` require a pointer.
func (e *Executed) GeneratedAtPtr() *time.Time {
	return &e.GeneratedAt
}

// EntriesByPercent returns the entries sorted ascending by Percent
// (value/goal). Used by the HTML and Markdown renderers to put the
// most-behind-goal rows first.
func (e *Executed) EntriesByPercent() []ExecutedEntry {
	out := make([]ExecutedEntry, len(e.Entries))
	copy(out, e.Entries)

	sort.SliceStable(out, func(i, j int) bool {
		return Percent(out[i].Value, out[i].Goal) < Percent(out[j].Value, out[j].Goal)
	})

	return out
}
```

Add `"sort"` to the import list of `internal/reports/run.go` if it is not already imported. The existing imports are:

```go
import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"

	"git.sr.ht/~mr_mattr/slowmonster/internal/tickets"
)
```

Replace with:

```go
import (
	"context"
	"fmt"
	"sort"
	"time"

	"github.com/google/uuid"

	"git.sr.ht/~mr_mattr/slowmonster/internal/tickets"
)
```

- [ ] **Step 5: Build the module**

Run: `go build ./...`
Expected: clean.

- [ ] **Step 6: Run tests**

Run: `just test`
Expected: PASS (no new tests in this task; just confirm nothing regressed).

- [ ] **Step 7: Lint**

Run: `just lint`
Expected: clean.

- [ ] **Step 8: Register the reports routes and add a nav link**

Use Edit on `web/server.go`. Find:

```go
	mux.Handle("POST /settings/timezone", h.requireAuth(http.HandlerFunc(h.setTimezone)))

	loggedMux := requestLogger(mux)
```

Replace with:

```go
	mux.Handle("POST /settings/timezone", h.requireAuth(http.HandlerFunc(h.setTimezone)))

	mux.Handle("GET /reports", h.requireAuth(http.HandlerFunc(h.reportsIndex)))
	mux.Handle("GET /reports/{name}", h.requireAuth(http.HandlerFunc(h.reportDetail)))

	loggedMux := requestLogger(mux)
```

Use Edit on `web/templates/layout.html`. Replace:

```html
    <div class="nav-links">
      <a href="/">Tickets</a>
      <form method="POST" action="/logout" class="inline">
        <button type="submit" class="link-button">Logout</button>
      </form>
    </div>
```

with:

```html
    <div class="nav-links">
      <a href="/">Tickets</a>
      <a href="/reports">Reports</a>
      <form method="POST" action="/logout" class="inline">
        <button type="submit" class="link-button">Logout</button>
      </form>
    </div>
```

(The `Priorities` nav link is added in Task 9 alongside its routes, so each commit's nav matches its routes.)

- [ ] **Step 9: Build, test, lint**

Run: `go build ./... && just test && just lint`
Expected: all clean.

- [ ] **Step 10: Commit**

```bash
git add web/handlers.go web/funcs.go web/handlers_reports.go web/server.go \
        web/templates/reports_list_page.html web/templates/report_detail.html \
        web/templates/layout.html \
        internal/reports/run.go
git -c include.path=$HOME/.config/codetyper/gitconfig commit -m "feat(web): add reports section"
```

---

## Task 9: Add priorities handlers + templates + routes + nav

**Files:**
- Create: `web/handlers_priorities.go`
- Create: `web/handlers_priorities_test.go`
- Create: `web/templates/priorities_list_page.html`
- Create: `web/templates/priority_page.html`
- Modify: `web/server.go`
- Modify: `web/templates/layout.html`

- [ ] **Step 1: Write the failing tests for the pure helpers**

Create `web/handlers_priorities_test.go`:

```go
package web

import (
	"testing"
	"time"

	"github.com/google/uuid"

	"git.sr.ht/~mr_mattr/slowmonster/internal/tickets"
)

func TestBucketByPriorityIgnoresUnprioritised(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 5, 5, 12, 0, 0, 0, time.UTC)

	int64p := func(n int64) *int64 { return &n }
	soon := now.Add(2 * 24 * time.Hour)

	tix := []tickets.Ticket{
		{ID: uuid.New(), Priority: int64p(1)},
		{ID: uuid.New(), Priority: int64p(1)},
		{ID: uuid.New(), DueDate: &soon}, // implicit P1
		{ID: uuid.New(), Priority: int64p(3)},
		{ID: uuid.New()},                   // unprioritised, must not appear
	}

	got := bucketByPriority(tix, now)

	wantP1, wantP3 := 3, 1

	var p1, p3 int

	for _, b := range got {
		switch b.Level {
		case 1:
			p1 = b.Count
		case 3:
			p3 = b.Count
		default:
			t.Errorf("unexpected level %d in bucket result", b.Level)
		}
	}

	if p1 != wantP1 {
		t.Errorf("P1 count = %d, want %d", p1, wantP1)
	}

	if p3 != wantP3 {
		t.Errorf("P3 count = %d, want %d", p3, wantP3)
	}
}

func TestBucketByPriorityResultIsSortedAscending(t *testing.T) {
	t.Parallel()

	now := time.Now()

	int64p := func(n int64) *int64 { return &n }

	tix := []tickets.Ticket{
		{ID: uuid.New(), Priority: int64p(5)},
		{ID: uuid.New(), Priority: int64p(1)},
		{ID: uuid.New(), Priority: int64p(3)},
	}

	got := bucketByPriority(tix, now)

	prev := int64(0)
	for _, b := range got {
		if b.Level <= prev {
			t.Errorf("levels not strictly ascending: %d after %d", b.Level, prev)
		}

		prev = b.Level
	}
}

func TestSortPriorityRowsDueThenStartThenID(t *testing.T) {
	t.Parallel()

	id := func(b byte) uuid.UUID {
		var u uuid.UUID
		u[0] = b
		return u
	}

	timeAt := func(day int) *time.Time {
		v := time.Date(2026, 5, day, 0, 0, 0, 0, time.UTC)
		return &v
	}

	rows := []priorityRow{
		{Ticket: tickets.Ticket{ID: id(3), DueDate: timeAt(20)}},
		{Ticket: tickets.Ticket{ID: id(1)}}, // no due date, no start time
		{Ticket: tickets.Ticket{ID: id(2), DueDate: timeAt(10)}},
		{Ticket: tickets.Ticket{ID: id(4), StartTime: timeAt(5)}},
	}

	sortPriorityRows(rows)

	wantOrder := []byte{2, 3, 4, 1}

	for i, want := range wantOrder {
		if rows[i].Ticket.ID[0] != want {
			t.Errorf("position %d: got id starting %d, want %d", i, rows[i].Ticket.ID[0], want)
		}
	}
}
```

- [ ] **Step 2: Run the tests to confirm they fail**

Run: `go test ./web/...`
Expected: build failure: `undefined: bucketByPriority`, `undefined: sortPriorityRows`, `undefined: priorityRow`.

- [ ] **Step 3: Extend `pageData` with the priority fields**

Use Edit on `web/handlers.go`. Replace this block (added in Task 7):

```go
	Reports  []reports.Report
	Report   *reports.Report
	Executed *reports.Executed
}
```

with:

```go
	Reports  []reports.Report
	Report   *reports.Report
	Executed *reports.Executed

	PriorityLevels []priorityCount
	PriorityLevel  int64
	PriorityRows   []priorityRow
}
```

The types `priorityCount` and `priorityRow` are defined next, in `web/handlers_priorities.go`.

- [ ] **Step 4: Create `web/handlers_priorities.go`**

```go
package web

import (
	"net/http"
	"sort"
	"strconv"
	"time"

	"github.com/google/uuid"

	"git.sr.ht/~mr_mattr/slowmonster/internal/tickets"
)

// priorityCount is one row on the priorities index page.
type priorityCount struct {
	Level int64
	Count int
}

// priorityRow is one row on a single priority page: the ticket plus its
// ancestor chain (root → immediate parent) for breadcrumb display.
type priorityRow struct {
	Ticket    tickets.Ticket
	Ancestors []tickets.Ticket
}

// prioritiesIndex renders the index of priority levels at which the user has
// at least one open ticket.
func (h *handlers) prioritiesIndex(w http.ResponseWriter, r *http.Request) {
	userID := userIDFromRequest(r)

	all, err := tickets.GetTicketsByUserID(r.Context(), userID)
	if err != nil {
		h.serverError(w, "loading tickets", err)
		return
	}

	open := filterOpen(all)
	levels := bucketByPriority(open, time.Now())

	h.render(w, r, "priorities_list_page.html", pageData{
		Title:          "Priorities",
		PriorityLevels: levels,
	})
}

// priorityPage renders a flat list of all open tickets at effective priority N.
func (h *handlers) priorityPage(w http.ResponseWriter, r *http.Request) {
	userID := userIDFromRequest(r)

	level, err := strconv.ParseInt(r.PathValue("n"), 10, 64)
	if err != nil || level <= 0 {
		http.NotFound(w, r)
		return
	}

	all, err := tickets.GetTicketsByUserID(r.Context(), userID)
	if err != nil {
		h.serverError(w, "loading tickets", err)
		return
	}

	open := filterOpen(all)

	now := time.Now()
	oneWeek := now.Add(7 * 24 * time.Hour)

	matches := make([]tickets.Ticket, 0)

	for _, t := range open {
		p, has := tickets.EffectivePriority(&t, now, oneWeek)
		if has && p == level {
			matches = append(matches, t)
		}
	}

	ids := make([]uuid.UUID, 0, len(matches))
	for _, t := range matches {
		ids = append(ids, t.ID)
	}

	ancestorsByID, err := tickets.GetAncestorsForMany(r.Context(), userID, ids)
	if err != nil {
		h.serverError(w, "loading breadcrumb ancestors", err)
		return
	}

	rows := make([]priorityRow, 0, len(matches))
	for _, t := range matches {
		// GetAncestorsForMany returns parent → root; reverse to root → parent
		// for display.
		anc := ancestorsByID[t.ID]
		reversed := make([]tickets.Ticket, len(anc))

		for i, a := range anc {
			reversed[len(anc)-1-i] = a
		}

		rows = append(rows, priorityRow{Ticket: t, Ancestors: reversed})
	}

	sortPriorityRows(rows)

	h.render(w, r, "priority_page.html", pageData{
		Title:         "Priority",
		PriorityLevel: level,
		PriorityRows:  rows,
	})
}

// bucketByPriority groups tickets by effective priority and returns the
// non-empty buckets sorted by level ascending. Tickets with no effective
// priority are dropped.
func bucketByPriority(tix []tickets.Ticket, now time.Time) []priorityCount {
	oneWeek := now.Add(7 * 24 * time.Hour)

	counts := make(map[int64]int)

	for _, t := range tix {
		p, has := tickets.EffectivePriority(&t, now, oneWeek)
		if !has {
			continue
		}

		counts[p]++
	}

	out := make([]priorityCount, 0, len(counts))
	for level, c := range counts {
		out = append(out, priorityCount{Level: level, Count: c})
	}

	sort.Slice(out, func(i, j int) bool {
		return out[i].Level < out[j].Level
	})

	return out
}

// sortPriorityRows orders rows for display within one priority bucket:
// due_date asc (nil last), then start_time asc (nil last), then id asc.
// `order` is intentionally ignored — it is per-parent and not comparable
// across the tree.
func sortPriorityRows(rows []priorityRow) {
	sort.SliceStable(rows, func(i, j int) bool {
		ti, tj := rows[i].Ticket, rows[j].Ticket

		if v := compareNilLast(ti.DueDate, tj.DueDate); v != 0 {
			return v < 0
		}

		if v := compareNilLast(ti.StartTime, tj.StartTime); v != 0 {
			return v < 0
		}

		return ti.ID.String() < tj.ID.String()
	})
}

// compareNilLast returns a negative, zero, or positive integer comparing two
// optional times. Nil sorts after a present value (so it sinks to the bottom
// of an ascending sort).
func compareNilLast(a, b *time.Time) int {
	switch {
	case a == nil && b == nil:
		return 0
	case a == nil:
		return 1
	case b == nil:
		return -1
	case a.Before(*b):
		return -1
	case a.After(*b):
		return 1
	}

	return 0
}
```

- [ ] **Step 5: Create `web/templates/priorities_list_page.html`**

```html
{{define "priorities_list_page.html"}}
<!DOCTYPE html>
<html lang="en">
<head>
  {{template "head"}}
  <title>Priorities - slowmonster</title>
</head>
<body>
  {{template "nav"}}
  <main>
    {{template "running_banner" .}}
    <div class="page-header">
      <h1>Priorities</h1>
    </div>
    {{if .PriorityLevels}}
    <ul class="priorities-list">
      {{range .PriorityLevels}}
      <li>
        <a href="/priority/{{.Level}}" hx-get="/priority/{{.Level}}" hx-target="main" hx-push-url="true">P{{.Level}}</a>
        <span class="muted">({{.Count}})</span>
      </li>
      {{end}}
    </ul>
    {{else}}
    <p class="empty">No prioritized tickets.</p>
    {{end}}
  </main>
  {{template "footer" .}}
</body>
</html>
{{end}}
```

- [ ] **Step 6: Create `web/templates/priority_page.html`**

```html
{{define "priority_page.html"}}
<!DOCTYPE html>
<html lang="en">
<head>
  {{template "head"}}
  <title>Priority {{.PriorityLevel}} - slowmonster</title>
</head>
<body>
  {{template "nav"}}
  <main>
    {{template "running_banner" .}}
    <div class="page-header">
      <h1>Priority {{.PriorityLevel}}</h1>
    </div>
    {{if .PriorityRows}}
    <ul class="priority-list">
      {{range .PriorityRows}}
      <li>
        {{if .Ancestors}}
        <div class="ancestor-path">
          {{range $i, $a := .Ancestors}}{{if $i}} › {{end}}<a href="/tickets/{{$a.ID}}" hx-get="/tickets/{{$a.ID}}" hx-target="main" hx-push-url="true">{{$a.Description}}</a>{{end}}
        </div>
        {{end}}
        <a href="/tickets/{{.Ticket.ID}}" hx-get="/tickets/{{.Ticket.ID}}" hx-target="main" hx-push-url="true">
          <span class="ticket-description{{if .Ticket.CompletedAt}} completed{{end}}">{{.Ticket.Description}}</span>
          {{if .Ticket.Priority}}<span class="badge priority">P{{.Ticket.Priority}}</span>{{end}}
          {{if .Ticket.DueDate}}<span class="badge due">Due {{formatDate .Ticket.DueDate}}</span>{{end}}
        </a>
      </li>
      {{end}}
    </ul>
    {{else}}
    <p class="empty">No tickets at this priority.</p>
    {{end}}
  </main>
  {{template "footer" .}}
</body>
</html>
{{end}}
```

- [ ] **Step 7: Register the priority routes in `web/server.go`**

Use Edit. Find the block left after Task 8:

```go
	mux.Handle("GET /reports", h.requireAuth(http.HandlerFunc(h.reportsIndex)))
	mux.Handle("GET /reports/{name}", h.requireAuth(http.HandlerFunc(h.reportDetail)))

	loggedMux := requestLogger(mux)
```

Replace with:

```go
	mux.Handle("GET /reports", h.requireAuth(http.HandlerFunc(h.reportsIndex)))
	mux.Handle("GET /reports/{name}", h.requireAuth(http.HandlerFunc(h.reportDetail)))
	mux.Handle("GET /priority", h.requireAuth(http.HandlerFunc(h.prioritiesIndex)))
	mux.Handle("GET /priority/{n}", h.requireAuth(http.HandlerFunc(h.priorityPage)))

	loggedMux := requestLogger(mux)
```

- [ ] **Step 8: Add the `Priorities` link to `web/templates/layout.html`**

Use Edit. Find the block left after Task 8:

```html
    <div class="nav-links">
      <a href="/">Tickets</a>
      <a href="/reports">Reports</a>
      <form method="POST" action="/logout" class="inline">
        <button type="submit" class="link-button">Logout</button>
      </form>
    </div>
```

Replace with:

```html
    <div class="nav-links">
      <a href="/">Tickets</a>
      <a href="/reports">Reports</a>
      <a href="/priority">Priorities</a>
      <form method="POST" action="/logout" class="inline">
        <button type="submit" class="link-button">Logout</button>
      </form>
    </div>
```

- [ ] **Step 9: Build the whole module**

Run: `go build ./...`
Expected: clean. If a build error fires, the most likely culprit is a missing import or typo introduced in this task; fix in place before continuing.

- [ ] **Step 10: Run all tests**

Run: `just test`
Expected: PASS. The new tests in `web/handlers_priorities_test.go` pass; nothing pre-existing regresses.

- [ ] **Step 11: Lint**

Run: `just lint`
Expected: clean (no new findings; pre-existing warnings unchanged).

- [ ] **Step 12: Smoke test in the browser**

Bring up the dev stack:

```bash
just dev
```

Then in a browser, with a logged-in session that has at least one report defined and tickets at multiple priorities:

1. Visit `http://localhost:8080/` — confirm `Reports` and `Priorities` links appear in the nav.
2. Click `Reports` → confirm the index lists each defined report, entry counts visible.
3. Click a report → confirm the detail table renders with the same column ordering as `slowmo sync`'s Markdown output, ticket cells link to ticket detail pages.
4. Click `Priorities` → confirm only levels with open tickets are listed.
5. Click `P1` → confirm tickets that are explicit P1 *or* due within 7 days appear; cross-tree (nested) tickets show their parent breadcrumb; closed tickets are absent; completed-but-not-closed tickets appear; ticket links navigate to detail pages.
6. Visit `/priority/0`, `/priority/-1`, `/priority/abc` — each must return 404.
7. Visit `/reports/no-such-report` — must return 404.

Stop the dev stack with Ctrl-C when satisfied.

- [ ] **Step 13: Commit**

```bash
git add web/handlers.go web/handlers_priorities.go web/handlers_priorities_test.go \
        web/server.go web/templates/priorities_list_page.html \
        web/templates/priority_page.html web/templates/layout.html
git -c include.path=$HOME/.config/codetyper/gitconfig commit -m "$(cat <<'EOF'
feat(web): add per-priority pages

A flat cross-tree page per effective-priority level, sorted by due
date then start time, with parent-path breadcrumbs for nested
tickets. Wired into the top nav alongside the reports section.
EOF
)"
```

---

## Self-Review Checklist

**Spec coverage:**
- Routes `/reports`, `/reports/{name}` — Task 8, Step 8.
- Routes `/priority`, `/priority/{n}` — Task 9, Step 7.
- Top nav `Reports` link — Task 8, Step 8. `Priorities` link — Task 9, Step 8.
- Reports index empty/populated states — `reports_list_page.html` in Task 8.
- Report detail table + sort + ticket links — `report_detail.html` in Task 8, helpers in `internal/reports/run.go` (Task 8 Step 4).
- Effective-priority semantics + dynamic discovery — `bucketByPriority` in Task 9.
- Priority page sort (due → start → id) — `sortPriorityRows` in Task 9.
- Closed filtered, completed shown — `filterOpen` (existing) in `priorityPage`.
- Parent-path breadcrumb — `Ancestors` reversal in `priorityPage`, rendered in `priority_page.html`.
- Shared formatters between Markdown and HTML — Task 1 + Task 2 + Task 8 Step 4.
- Helper `GetByName`, `RunOne`, `GetAncestorsForMany`, `EffectivePriority` — Tasks 4, 5, 6, 3.
- 404 paths — Task 9 (priority), Task 8 (report).
- Out-of-scope items (no edit/delete UI, no caching, no drag-reorder, no extra timer controls) — none of the tasks add them.

**Placeholder scan:** No "TBD"/"TODO"/"appropriate"/"as needed" — every code block is concrete and self-contained.

**Type consistency:**
- `priorityCount{Level int64, Count int}` and `priorityRow{Ticket, Ancestors}` declared in `handlers_priorities.go`, referenced in `pageData`.
- `EffectivePriority(t *Ticket, now, oneWeek time.Time) (int64, bool)` signature consistent across the rename, the new tests, the bucket helper, and the priority handler.
- `GetAncestorsForMany(ctx, userID, []uuid.UUID) (map[uuid.UUID][]Ticket, error)` consistent between definition (Task 6) and call site (Task 9).
- Template func registrations (`formatValue`, `formatGoal`, `formatPercent`, `formatDelta`) match how the templates call them.
- `Executed.GeneratedAtPtr()` and `Executed.EntriesByPercent()` defined in Task 8 Step 4 and used in `report_detail.html`.
