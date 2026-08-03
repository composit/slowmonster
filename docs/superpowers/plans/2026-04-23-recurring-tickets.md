# Recurring Tickets Implementation Plan

> **Superseded (2026-08-03):** completion no longer clears `priority`/`order`, and past-start tickets are no longer promoted to priority 2 — see [2026-08-03-unstarted-priority-group-design.md](../specs/2026-08-03-unstarted-priority-group-design.md).

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add an optional recurrence interval to tickets. When a recurring ticket is marked complete, the server shifts `start_time`/`due_date` forward to the next future occurrence using a hidden anchor for "sticky" day-of-month, then clears `completed_at`, `priority`, and `order`.

**Architecture:** All scheduling logic lives in `internal/tickets`. Pure helpers (`advance`, `addMonthsClamped`, `addYearsClamped`, `applyAnchorLifecycle`, `applyRecurrence`, `validateTicket`) are unit-tested without a DB. They are wired into `CreateTicket` / `UpdateTicket` which load/merge old state, run lifecycle, validate, optionally fire recurrence, then write. The wire format gains four optional fields; the YAML sync gains two (anchors are server-owned).

**Tech Stack:** Go, pgx/v5, postgres, protobuf/grpc, htmx web UI.

**Spec:** `docs/superpowers/specs/2026-04-23-recurring-tickets-design.md`

**Deferred scope:** DB integration tests for `CreateTicket` / `UpdateTicket` behavior. The repo has no `//go:build integrationTest` harness yet (mirrors the deferral in `2026-04-22-average-report-type.md`). Adding one is a separate plan. For this feature: pure-function unit tests for all logic that can be extracted from the DB layer, conversion round-trip tests for gRPC + YAML + slowmo struct, and manual verification against the dev DB in Task 14.

**Commit signing note:** This repo enforces GPG-signed commits via `git -c include.path=$HOME/.config/codetyper/gitconfig commit ...`. Every `git commit` step below uses this form. If pinentry times out, the user must unlock GPG and rerun the commit; do not amend.

---

## File Structure

| File | Action | Responsibility |
|------|--------|----------------|
| `internal/migrations/15_add_recurrence_to_tickets.up.sql` | Create | Schema migration: 4 columns + CHECK constraints |
| `internal/migrations/15_add_recurrence_to_tickets.down.sql` | Create | Drop the 4 columns |
| `internal/tickets/ticket.go` | Modify | Ticket struct gains 4 fields; SQL column list, INSERT, UPDATE updated; CreateTicket/UpdateTicket call lifecycle/validation/recurrence helpers |
| `internal/tickets/recurrence.go` | Create | Pure scheduling helpers: `advance`, `addMonthsClamped`, `addYearsClamped`, `applyAnchorLifecycle`, `applyRecurrence` |
| `internal/tickets/recurrence_test.go` | Create | Unit tests for the pure helpers |
| `internal/tickets/validate.go` | Create | `validateTicket` + sentinel errors |
| `internal/tickets/validate_test.go` | Create | Unit tests for `validateTicket` |
| `api/ticket.proto` | Modify | 4 new optional fields |
| `api/ticket.pb.go`, `api/ticket_grpc.pb.go` | Regenerate | From updated proto |
| `api/ticket_handler.go` | Modify | `aToTicket` / `ticketToA` round-trip new fields |
| `api/ticket_handler_test.go` | Modify | Round-trip cases for new fields |
| `slowmo/tickets/ticket.go` | Modify | Slowmo Ticket struct + `AToTicket` round-trip |
| `slowmo/sync/marshal.go` | Modify | `FileTicket` gains 2 fields; `apiToFileTicket` / `FileTicketToAPI` round-trip; `validateFileTicket` checks recurrence shape |
| `slowmo/sync/marshal_test.go` | Modify | Round-trip + validation tests |
| `web/templates/ticket_form.html` | Modify | 3 new inputs (start_time, due_date, recurrence pair) |
| `web/handlers.go` | Modify | `createTicket` / `updateTicket` parse new fields |

---

## Task 1: Migration

**Files:**
- Create: `internal/migrations/15_add_recurrence_to_tickets.up.sql`
- Create: `internal/migrations/15_add_recurrence_to_tickets.down.sql`

- [ ] **Step 1: Write up migration**

Create `internal/migrations/15_add_recurrence_to_tickets.up.sql`:

```sql
ALTER TABLE tickets
    ADD COLUMN recurrence_count INTEGER,
    ADD COLUMN recurrence_unit TEXT,
    ADD COLUMN start_time_anchor TIMESTAMPTZ,
    ADD COLUMN due_date_anchor TIMESTAMPTZ;

ALTER TABLE tickets
    ADD CONSTRAINT recurrence_count_positive
        CHECK (recurrence_count IS NULL OR recurrence_count > 0);

ALTER TABLE tickets
    ADD CONSTRAINT recurrence_unit_valid
        CHECK (recurrence_unit IS NULL OR recurrence_unit IN ('day', 'week', 'month', 'year'));

ALTER TABLE tickets
    ADD CONSTRAINT recurrence_both_or_neither
        CHECK ((recurrence_count IS NULL) = (recurrence_unit IS NULL));
```

- [ ] **Step 2: Write down migration**

Create `internal/migrations/15_add_recurrence_to_tickets.down.sql`:

```sql
ALTER TABLE tickets
    DROP CONSTRAINT IF EXISTS recurrence_both_or_neither;

ALTER TABLE tickets
    DROP CONSTRAINT IF EXISTS recurrence_unit_valid;

ALTER TABLE tickets
    DROP CONSTRAINT IF EXISTS recurrence_count_positive;

ALTER TABLE tickets
    DROP COLUMN IF EXISTS due_date_anchor,
    DROP COLUMN IF EXISTS start_time_anchor,
    DROP COLUMN IF EXISTS recurrence_unit,
    DROP COLUMN IF EXISTS recurrence_count;
```

- [ ] **Step 3: Verify migrations are picked up by the embed.FS**

Run: `cd /home/matt/codes/src/sr.ht/mr_mattr/slowmonster && go build ./internal/migrations/...`
Expected: build succeeds (the `//go:embed *.sql` line in `internal/migrations/embed.go` includes the new files automatically).

- [ ] **Step 4: Commit**

```bash
git add internal/migrations/15_add_recurrence_to_tickets.up.sql internal/migrations/15_add_recurrence_to_tickets.down.sql
git -c include.path=$HOME/.config/codetyper/gitconfig commit -m "add recurrence migration"
```

---

## Task 2: Backend Ticket struct + SQL plumbing

**Files:**
- Modify: `internal/tickets/ticket.go`

This task only adds the four fields to the struct, the SQL column list, and the INSERT/UPDATE statements. No logic yet — just enough that the columns can be read and written. Logic comes in later tasks.

- [ ] **Step 1: Add fields to `Ticket` struct**

In `internal/tickets/ticket.go`, replace the `Ticket` struct (lines 22-37) with:

```go
// Ticket is an activity that a user can log time or amounts against.
type Ticket struct {
	ClosedAt        *time.Time `db:"closed_at" json:"closed_at"`
	CompletedAt     *time.Time `db:"completed_at" json:"completed_at"`
	StartTime       *time.Time `db:"start_time" json:"start_time"`
	DueDate         *time.Time `db:"due_date" json:"due_date"`
	StartTimeAnchor *time.Time `db:"start_time_anchor" json:"start_time_anchor"`
	DueDateAnchor   *time.Time `db:"due_date_anchor" json:"due_date_anchor"`
	CreatedAt       time.Time  `db:"created_at" json:"created_at"`
	UpdatedAt       time.Time  `db:"updated_at" json:"updated_at"`
	ParentID        *uuid.UUID `db:"parent_id" json:"parent_id"`
	Description     string     `db:"description" json:"description"`
	Notes           string     `db:"notes" json:"notes"`
	RecurrenceUnit  *string    `db:"recurrence_unit" json:"recurrence_unit"`
	ID              uuid.UUID  `db:"id" json:"id"`
	UserID          uuid.UUID  `db:"user_id" json:"user_id"`
	Priority        *int64     `db:"priority" json:"priority"`
	RecurrenceCount *int64     `db:"recurrence_count" json:"recurrence_count"`
	Order           *float64   `db:"order" json:"order"`
	DaysInWeek      float32    `db:"days_in_week" json:"days_in_week"`
}
```

- [ ] **Step 2: Update column list constant**

In `internal/tickets/ticket.go`, replace the `ticketColumns` constant (line 19) with:

```go
const ticketColumns = `id, user_id, description, notes, closed_at, completed_at, days_in_week, priority, "order", parent_id, start_time, due_date, recurrence_count, recurrence_unit, start_time_anchor, due_date_anchor, created_at, updated_at`
```

- [ ] **Step 3: Update the recursive `GetAncestors` query**

In `internal/tickets/ticket.go`, locate the `GetAncestors` function. Replace its inline column list inside the `UNION ALL` branch with the new column set. The full updated function:

```go
// GetAncestors returns the chain of ancestors for a ticket, from immediate parent to root.
func GetAncestors(ctx context.Context, userID, ticketID uuid.UUID) ([]Ticket, error) {
	rows, err := database.Pool.Query(ctx,
		`WITH RECURSIVE ancestors AS (
			SELECT `+ticketColumns+`
			FROM tickets WHERE id = (SELECT parent_id FROM tickets WHERE id = @ticket_id AND user_id = @user_id)
			UNION ALL
			SELECT t.id, t.user_id, t.description, t.notes, t.closed_at, t.completed_at, t.days_in_week, t.priority, t."order", t.parent_id, t.start_time, t.due_date, t.recurrence_count, t.recurrence_unit, t.start_time_anchor, t.due_date_anchor, t.created_at, t.updated_at
			FROM tickets t JOIN ancestors a ON t.id = a.parent_id
		)
		SELECT `+ticketColumns+` FROM ancestors`,
		pgx.NamedArgs{"ticket_id": ticketID, "user_id": userID})
	if err != nil {
		return nil, fmt.Errorf("error fetching ancestors: %w", err)
	}

	ancestors, err := pgx.CollectRows(rows, pgx.RowToStructByName[Ticket])
	if err != nil {
		return nil, fmt.Errorf("error collecting ancestor rows: %w", err)
	}

	for i, j := 0, len(ancestors)-1; i < j; i, j = i+1, j-1 {
		ancestors[i], ancestors[j] = ancestors[j], ancestors[i]
	}

	return ancestors, nil
}
```

- [ ] **Step 4: Update INSERT in CreateTicket**

In `internal/tickets/ticket.go`, replace the `INSERT` SQL inside `CreateTicket` (lines 135-151) with:

```go
	err := database.Pool.QueryRow(ctx,
		`INSERT INTO tickets (id, user_id, description, notes, closed_at, completed_at, days_in_week, priority, "order", parent_id, start_time, due_date, recurrence_count, recurrence_unit, start_time_anchor, due_date_anchor) VALUES (@id, @user_id, @description, @notes, @closed_at, @completed_at, @days_in_week, @priority, @order, @parent_id, @start_time, @due_date, @recurrence_count, @recurrence_unit, @start_time_anchor, @due_date_anchor) RETURNING created_at, updated_at`,
		pgx.NamedArgs{
			"id":                 ticket.ID,
			"user_id":            ticket.UserID,
			"description":        ticket.Description,
			"notes":              ticket.Notes,
			"closed_at":          ticket.ClosedAt,
			"completed_at":       ticket.CompletedAt,
			"days_in_week":       ticket.DaysInWeek,
			"priority":           ticket.Priority,
			"order":              ticket.Order,
			"parent_id":          ticket.ParentID,
			"start_time":         ticket.StartTime,
			"due_date":           ticket.DueDate,
			"recurrence_count":   ticket.RecurrenceCount,
			"recurrence_unit":    ticket.RecurrenceUnit,
			"start_time_anchor":  ticket.StartTimeAnchor,
			"due_date_anchor":    ticket.DueDateAnchor,
		},
	).Scan(&ticket.CreatedAt, &ticket.UpdatedAt)
```

- [ ] **Step 5: Update UPDATE in UpdateTicket**

In `internal/tickets/ticket.go`, replace the `UPDATE` SQL inside `UpdateTicket` (lines 192-207) with:

```go
	err = database.Pool.QueryRow(ctx,
		`UPDATE tickets SET description = @description, notes = @notes, closed_at = @closed_at, completed_at = @completed_at, days_in_week = @days_in_week, priority = @priority, "order" = @order, parent_id = @parent_id, start_time = @start_time, due_date = @due_date, recurrence_count = @recurrence_count, recurrence_unit = @recurrence_unit, start_time_anchor = @start_time_anchor, due_date_anchor = @due_date_anchor WHERE user_id = @user_id AND id = @id RETURNING updated_at`,
		pgx.NamedArgs{
			"description":        newTicket.Description,
			"notes":              newTicket.Notes,
			"closed_at":          newTicket.ClosedAt,
			"completed_at":       newTicket.CompletedAt,
			"days_in_week":       newTicket.DaysInWeek,
			"priority":           newTicket.Priority,
			"order":              newTicket.Order,
			"parent_id":          newTicket.ParentID,
			"start_time":         newTicket.StartTime,
			"due_date":           newTicket.DueDate,
			"recurrence_count":   newTicket.RecurrenceCount,
			"recurrence_unit":    newTicket.RecurrenceUnit,
			"start_time_anchor":  newTicket.StartTimeAnchor,
			"due_date_anchor":    newTicket.DueDateAnchor,
			"user_id":            newTicket.UserID,
			"id":                 newTicket.ID,
		}).Scan(&newTicket.UpdatedAt)
```

- [ ] **Step 6: Update `mergeTicket`**

In `internal/tickets/ticket.go`, replace `mergeTicket` (lines 217-230) with:

```go
func mergeTicket(old, updated *Ticket) *Ticket {
	old.Description = updated.Description
	old.Notes = updated.Notes
	old.Priority = updated.Priority
	old.Order = updated.Order
	old.DaysInWeek = updated.DaysInWeek
	old.ParentID = updated.ParentID
	old.ClosedAt = updated.ClosedAt
	old.CompletedAt = updated.CompletedAt
	old.StartTime = updated.StartTime
	old.DueDate = updated.DueDate
	old.RecurrenceCount = updated.RecurrenceCount
	old.RecurrenceUnit = updated.RecurrenceUnit
	// Anchors are server-owned and not merged from user input.
	// They are managed by applyAnchorLifecycle (Task 8).

	return old
}
```

- [ ] **Step 7: Build to verify**

Run: `cd /home/matt/codes/src/sr.ht/mr_mattr/slowmonster && go build ./...`
Expected: success.

- [ ] **Step 8: Commit**

```bash
git add internal/tickets/ticket.go
git -c include.path=$HOME/.config/codetyper/gitconfig commit -m "extend ticket struct and sql for recurrence columns"
```

---

## Task 3: Pure recurrence helpers

**Files:**
- Create: `internal/tickets/recurrence.go`
- Create: `internal/tickets/recurrence_test.go`

This task introduces `addMonthsClamped`, `addYearsClamped`, and `advance` as pure functions, fully unit-tested.

- [ ] **Step 1: Write the failing tests**

Create `internal/tickets/recurrence_test.go`:

```go
package tickets

import (
	"testing"
	"time"
)

func TestAddMonthsClamped(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		in     time.Time
		months int
		want   time.Time
	}{
		{
			name:   "no clamp needed (day <= 28)",
			in:     time.Date(2025, time.January, 15, 9, 30, 0, 0, time.UTC),
			months: 1,
			want:   time.Date(2025, time.February, 15, 9, 30, 0, 0, time.UTC),
		},
		{
			name:   "Jan 30 + 1 month clamps to Feb 28 (non-leap year)",
			in:     time.Date(2025, time.January, 30, 9, 30, 0, 0, time.UTC),
			months: 1,
			want:   time.Date(2025, time.February, 28, 9, 30, 0, 0, time.UTC),
		},
		{
			name:   "Jan 30 + 1 month clamps to Feb 29 (leap year)",
			in:     time.Date(2024, time.January, 30, 9, 30, 0, 0, time.UTC),
			months: 1,
			want:   time.Date(2024, time.February, 29, 9, 30, 0, 0, time.UTC),
		},
		{
			name:   "Jan 30 + 2 months stays on the 30th",
			in:     time.Date(2025, time.January, 30, 0, 0, 0, 0, time.UTC),
			months: 2,
			want:   time.Date(2025, time.March, 30, 0, 0, 0, 0, time.UTC),
		},
		{
			name:   "Mar 31 + 1 month clamps to Apr 30",
			in:     time.Date(2025, time.March, 31, 0, 0, 0, 0, time.UTC),
			months: 1,
			want:   time.Date(2025, time.April, 30, 0, 0, 0, 0, time.UTC),
		},
		{
			name:   "year rollover",
			in:     time.Date(2025, time.November, 15, 12, 0, 0, 0, time.UTC),
			months: 3,
			want:   time.Date(2026, time.February, 15, 12, 0, 0, 0, time.UTC),
		},
		{
			name:   "12 months = 1 year exactly",
			in:     time.Date(2025, time.January, 30, 0, 0, 0, 0, time.UTC),
			months: 12,
			want:   time.Date(2026, time.January, 30, 0, 0, 0, 0, time.UTC),
		},
		{
			name:   "preserves nanoseconds",
			in:     time.Date(2025, time.January, 15, 1, 2, 3, 456, time.UTC),
			months: 1,
			want:   time.Date(2025, time.February, 15, 1, 2, 3, 456, time.UTC),
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := addMonthsClamped(tc.in, tc.months)
			if !got.Equal(tc.want) {
				t.Errorf("got %v, want %v", got, tc.want)
			}
		})
	}
}

func TestAddYearsClamped(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		in    time.Time
		years int
		want  time.Time
	}{
		{
			name:  "Feb 29 leap to non-leap year clamps to Feb 28",
			in:    time.Date(2024, time.February, 29, 9, 30, 0, 0, time.UTC),
			years: 1,
			want:  time.Date(2025, time.February, 28, 9, 30, 0, 0, time.UTC),
		},
		{
			name:  "Feb 29 leap to leap year stays Feb 29",
			in:    time.Date(2024, time.February, 29, 0, 0, 0, 0, time.UTC),
			years: 4,
			want:  time.Date(2028, time.February, 29, 0, 0, 0, 0, time.UTC),
		},
		{
			name:  "ordinary date passes through",
			in:    time.Date(2025, time.July, 15, 12, 0, 0, 0, time.UTC),
			years: 3,
			want:  time.Date(2028, time.July, 15, 12, 0, 0, 0, time.UTC),
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := addYearsClamped(tc.in, tc.years)
			if !got.Equal(tc.want) {
				t.Errorf("got %v, want %v", got, tc.want)
			}
		})
	}
}

func TestAdvance(t *testing.T) {
	t.Parallel()

	anchor := time.Date(2025, time.January, 30, 9, 0, 0, 0, time.UTC)

	tests := []struct {
		name  string
		n     int64
		count int64
		unit  string
		want  time.Time
	}{
		{"day n=1 count=1", 1, 1, "day", time.Date(2025, time.January, 31, 9, 0, 0, 0, time.UTC)},
		{"day n=2 count=3", 2, 3, "day", time.Date(2025, time.February, 5, 9, 0, 0, 0, time.UTC)},
		{"week n=1 count=1", 1, 1, "week", time.Date(2025, time.February, 6, 9, 0, 0, 0, time.UTC)},
		{"week n=2 count=2", 2, 2, "week", time.Date(2025, time.February, 27, 9, 0, 0, 0, time.UTC)},
		{"month n=1 count=1 clamps", 1, 1, "month", time.Date(2025, time.February, 28, 9, 0, 0, 0, time.UTC)},
		{"month n=2 count=1 sticky", 2, 1, "month", time.Date(2025, time.March, 30, 9, 0, 0, 0, time.UTC)},
		{"year n=1 count=1", 1, 1, "year", time.Date(2026, time.January, 30, 9, 0, 0, 0, time.UTC)},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := advance(anchor, tc.n, tc.count, tc.unit)
			if !got.Equal(tc.want) {
				t.Errorf("got %v, want %v", got, tc.want)
			}
		})
	}
}
```

- [ ] **Step 2: Run the tests, expect failure**

Run: `cd /home/matt/codes/src/sr.ht/mr_mattr/slowmonster && go test -race ./internal/tickets/ -run 'TestAddMonthsClamped|TestAddYearsClamped|TestAdvance'`
Expected: FAIL — undefined: `addMonthsClamped`, `addYearsClamped`, `advance`.

- [ ] **Step 3: Write the implementation**

Create `internal/tickets/recurrence.go`:

```go
package tickets

import "time"

// Recurrence unit values stored in the recurrence_unit column.
const (
	recurrenceUnitDay   = "day"
	recurrenceUnitWeek  = "week"
	recurrenceUnitMonth = "month"
	recurrenceUnitYear  = "year"
)

// advance returns anchor shifted forward by n full intervals, where each
// interval is `count` of the given unit. Day and week use exact arithmetic.
// Month and year use sticky day-of-month clamping (see addMonthsClamped /
// addYearsClamped).
func advance(anchor time.Time, n, count int64, unit string) time.Time {
	steps := int(n * count)

	switch unit {
	case recurrenceUnitDay:
		return anchor.AddDate(0, 0, steps)
	case recurrenceUnitWeek:
		return anchor.AddDate(0, 0, 7*steps)
	case recurrenceUnitMonth:
		return addMonthsClamped(anchor, steps)
	case recurrenceUnitYear:
		return addYearsClamped(anchor, steps)
	}

	return anchor
}

// addMonthsClamped advances t by `months` calendar months, clamping the day
// of month to the last day of the target month if it would overflow. Time of
// day and location are preserved.
//
// Example: Jan 30 + 1 month → Feb 28 (or Feb 29 in a leap year), not Mar 2.
func addMonthsClamped(t time.Time, months int) time.Time {
	year, month, day := t.Date()
	totalMonth := int(month) - 1 + months
	newYear := year + totalMonth/12
	newMonth := time.Month(totalMonth%12 + 1)

	// Day 0 of (newMonth+1) is the last day of newMonth.
	lastDay := time.Date(newYear, newMonth+1, 0, 0, 0, 0, 0, t.Location()).Day()
	if day > lastDay {
		day = lastDay
	}

	return time.Date(newYear, newMonth, day, t.Hour(), t.Minute(), t.Second(), t.Nanosecond(), t.Location())
}

// addYearsClamped advances t by `years` calendar years. Only Feb 29 into a
// non-leap year requires clamping (to Feb 28); all other dates pass through.
func addYearsClamped(t time.Time, years int) time.Time {
	year, month, day := t.Date()
	newYear := year + years

	if month == time.February && day == 29 && !isLeapYear(newYear) {
		day = 28
	}

	return time.Date(newYear, month, day, t.Hour(), t.Minute(), t.Second(), t.Nanosecond(), t.Location())
}

func isLeapYear(year int) bool {
	if year%400 == 0 {
		return true
	}

	if year%100 == 0 {
		return false
	}

	return year%4 == 0
}
```

- [ ] **Step 4: Run the tests, expect pass**

Run: `cd /home/matt/codes/src/sr.ht/mr_mattr/slowmonster && go test -race ./internal/tickets/ -run 'TestAddMonthsClamped|TestAddYearsClamped|TestAdvance'`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/tickets/recurrence.go internal/tickets/recurrence_test.go
git -c include.path=$HOME/.config/codetyper/gitconfig commit -m "add pure recurrence date helpers"
```

---

## Task 4: validateTicket and sentinel errors

**Files:**
- Create: `internal/tickets/validate.go`
- Create: `internal/tickets/validate_test.go`

- [ ] **Step 1: Write the failing tests**

Create `internal/tickets/validate_test.go`:

```go
package tickets

import (
	"errors"
	"testing"
	"time"
)

func TestValidateTicket(t *testing.T) {
	t.Parallel()

	now := time.Date(2025, time.January, 1, 0, 0, 0, 0, time.UTC)
	later := now.Add(24 * time.Hour)

	int64p := func(i int64) *int64 { return &i }
	strp := func(s string) *string { return &s }

	tests := []struct {
		name    string
		ticket  Ticket
		wantErr error
	}{
		{
			name:    "no recurrence is fine",
			ticket:  Ticket{Description: "ok"},
			wantErr: nil,
		},
		{
			name: "recurrence count without unit is incomplete",
			ticket: Ticket{
				Description:     "x",
				RecurrenceCount: int64p(3),
				StartTime:       &now,
			},
			wantErr: ErrRecurrenceIncomplete,
		},
		{
			name: "recurrence unit without count is incomplete",
			ticket: Ticket{
				Description:    "x",
				RecurrenceUnit: strp("week"),
				StartTime:      &now,
			},
			wantErr: ErrRecurrenceIncomplete,
		},
		{
			name: "recurrence count zero is non-positive",
			ticket: Ticket{
				Description:     "x",
				RecurrenceCount: int64p(0),
				RecurrenceUnit:  strp("day"),
				StartTime:       &now,
			},
			wantErr: ErrRecurrenceNonPositive,
		},
		{
			name: "recurrence count negative is non-positive",
			ticket: Ticket{
				Description:     "x",
				RecurrenceCount: int64p(-1),
				RecurrenceUnit:  strp("day"),
				StartTime:       &now,
			},
			wantErr: ErrRecurrenceNonPositive,
		},
		{
			name: "recurrence unit not in enum",
			ticket: Ticket{
				Description:     "x",
				RecurrenceCount: int64p(1),
				RecurrenceUnit:  strp("fortnight"),
				StartTime:       &now,
			},
			wantErr: ErrRecurrenceUnitInvalid,
		},
		{
			name: "recurrence with no anchor",
			ticket: Ticket{
				Description:     "x",
				RecurrenceCount: int64p(1),
				RecurrenceUnit:  strp("day"),
			},
			wantErr: ErrRecurrenceNeedsAnchor,
		},
		{
			name: "recurrence with start_time only is fine",
			ticket: Ticket{
				Description:     "x",
				RecurrenceCount: int64p(1),
				RecurrenceUnit:  strp("day"),
				StartTime:       &now,
			},
			wantErr: nil,
		},
		{
			name: "recurrence with due_date only is fine",
			ticket: Ticket{
				Description:     "x",
				RecurrenceCount: int64p(1),
				RecurrenceUnit:  strp("day"),
				DueDate:         &now,
			},
			wantErr: nil,
		},
		{
			name: "due_date before start_time fails",
			ticket: Ticket{
				Description: "x",
				StartTime:   &later,
				DueDate:     &now,
			},
			wantErr: ErrDueBeforeStart,
		},
		{
			name: "due_date equal to start_time fails (must be strictly after)",
			ticket: Ticket{
				Description: "x",
				StartTime:   &now,
				DueDate:     &now,
			},
			wantErr: ErrDueBeforeStart,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			err := validateTicket(&tc.ticket)
			if !errors.Is(err, tc.wantErr) {
				t.Errorf("got %v, want %v", err, tc.wantErr)
			}
		})
	}
}
```

- [ ] **Step 2: Run tests, expect failure**

Run: `cd /home/matt/codes/src/sr.ht/mr_mattr/slowmonster && go test -race ./internal/tickets/ -run TestValidateTicket`
Expected: FAIL — undefined: `validateTicket`, `ErrRecurrenceIncomplete`, etc.

- [ ] **Step 3: Write the implementation**

Create `internal/tickets/validate.go`:

```go
package tickets

import "errors"

// Validation sentinel errors. Each is mapped at the surface (gRPC, web,
// sync) to a user-facing message.
var (
	ErrRecurrenceIncomplete  = errors.New("recurrence_count and recurrence_unit must be set together")
	ErrRecurrenceNonPositive = errors.New("recurrence_count must be at least 1")
	ErrRecurrenceUnitInvalid = errors.New("recurrence_unit must be one of: day, week, month, year")
	ErrRecurrenceNeedsAnchor = errors.New("recurring tickets require start_time or due_date")
	ErrDueBeforeStart        = errors.New("due_date must be strictly after start_time")
)

// validateTicket checks cross-field invariants. Database CHECK constraints
// catch the same recurrence-shape errors, but this layer surfaces them as
// typed errors with friendlier messages.
func validateTicket(t *Ticket) error {
	hasCount := t.RecurrenceCount != nil
	hasUnit := t.RecurrenceUnit != nil

	if hasCount != hasUnit {
		return ErrRecurrenceIncomplete
	}

	if hasCount {
		if *t.RecurrenceCount < 1 {
			return ErrRecurrenceNonPositive
		}

		switch *t.RecurrenceUnit {
		case recurrenceUnitDay, recurrenceUnitWeek, recurrenceUnitMonth, recurrenceUnitYear:
		default:
			return ErrRecurrenceUnitInvalid
		}

		if t.StartTime == nil && t.DueDate == nil {
			return ErrRecurrenceNeedsAnchor
		}
	}

	if t.StartTime != nil && t.DueDate != nil && !t.DueDate.After(*t.StartTime) {
		return ErrDueBeforeStart
	}

	return nil
}
```

- [ ] **Step 4: Run tests, expect pass**

Run: `cd /home/matt/codes/src/sr.ht/mr_mattr/slowmonster && go test -race ./internal/tickets/ -run TestValidateTicket`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/tickets/validate.go internal/tickets/validate_test.go
git -c include.path=$HOME/.config/codetyper/gitconfig commit -m "add ticket validation with recurrence rules"
```

---

## Task 5: applyAnchorLifecycle pure function

**Files:**
- Modify: `internal/tickets/recurrence.go` (append)
- Modify: `internal/tickets/recurrence_test.go` (append)

The lifecycle is described in the spec under "Anchor lifecycle". We implement it as a pure function operating on `(old, merged *Ticket)` so it can be tested without the DB.

- [ ] **Step 1: Append the failing test**

Append to `internal/tickets/recurrence_test.go`:

```go
func TestApplyAnchorLifecycle(t *testing.T) {
	t.Parallel()

	jan1 := time.Date(2025, time.January, 1, 9, 0, 0, 0, time.UTC)
	feb1 := time.Date(2025, time.February, 1, 9, 0, 0, 0, time.UTC)

	int64p := func(i int64) *int64 { return &i }
	strp := func(s string) *string { return &s }
	timep := func(tt time.Time) *time.Time { return &tt }

	tests := []struct {
		name             string
		old              Ticket
		merged           Ticket
		wantStartAnchor  *time.Time
		wantDueAnchor    *time.Time
	}{
		{
			name: "recurrence newly added with start_time snapshots anchor",
			old:  Ticket{StartTime: timep(jan1)},
			merged: Ticket{
				StartTime:       timep(jan1),
				RecurrenceCount: int64p(1),
				RecurrenceUnit:  strp("month"),
			},
			wantStartAnchor: timep(jan1),
			wantDueAnchor:   nil,
		},
		{
			name: "recurrence newly added with due_date snapshots anchor",
			old:  Ticket{DueDate: timep(feb1)},
			merged: Ticket{
				DueDate:         timep(feb1),
				RecurrenceCount: int64p(2),
				RecurrenceUnit:  strp("week"),
			},
			wantStartAnchor: nil,
			wantDueAnchor:   timep(feb1),
		},
		{
			name: "recurrence removed clears anchors",
			old: Ticket{
				StartTime:       timep(jan1),
				StartTimeAnchor: timep(jan1),
				RecurrenceCount: int64p(1),
				RecurrenceUnit:  strp("day"),
			},
			merged: Ticket{
				StartTime:       timep(jan1),
				StartTimeAnchor: timep(jan1), // stale carryover from old, should be cleared
			},
			wantStartAnchor: nil,
			wantDueAnchor:   nil,
		},
		{
			name: "start_time changed under active recurrence updates anchor",
			old: Ticket{
				StartTime:       timep(jan1),
				StartTimeAnchor: timep(jan1),
				RecurrenceCount: int64p(1),
				RecurrenceUnit:  strp("month"),
			},
			merged: Ticket{
				StartTime:       timep(feb1),
				StartTimeAnchor: timep(jan1), // user input never carries anchor; it's old's value pre-lifecycle
				RecurrenceCount: int64p(1),
				RecurrenceUnit:  strp("month"),
			},
			wantStartAnchor: timep(feb1),
			wantDueAnchor:   nil,
		},
		{
			name: "unchanged ticket keeps anchors",
			old: Ticket{
				StartTime:       timep(jan1),
				StartTimeAnchor: timep(jan1),
				RecurrenceCount: int64p(1),
				RecurrenceUnit:  strp("month"),
			},
			merged: Ticket{
				StartTime:       timep(jan1),
				StartTimeAnchor: timep(jan1),
				RecurrenceCount: int64p(1),
				RecurrenceUnit:  strp("month"),
			},
			wantStartAnchor: timep(jan1),
			wantDueAnchor:   nil,
		},
		{
			name: "no recurrence and no anchors stays clean",
			old:  Ticket{StartTime: timep(jan1)},
			merged: Ticket{
				StartTime: timep(feb1),
			},
			wantStartAnchor: nil,
			wantDueAnchor:   nil,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			merged := tc.merged
			applyAnchorLifecycle(&tc.old, &merged)

			if !timeEqualPtr(merged.StartTimeAnchor, tc.wantStartAnchor) {
				t.Errorf("StartTimeAnchor: got %v, want %v", merged.StartTimeAnchor, tc.wantStartAnchor)
			}

			if !timeEqualPtr(merged.DueDateAnchor, tc.wantDueAnchor) {
				t.Errorf("DueDateAnchor: got %v, want %v", merged.DueDateAnchor, tc.wantDueAnchor)
			}
		})
	}
}
```

> The test calls `timeEqualPtr`. That helper is defined in `recurrence.go` in Step 3 — same package, so the test sees it.

- [ ] **Step 2: Run, expect failure**

Run: `cd /home/matt/codes/src/sr.ht/mr_mattr/slowmonster && go test -race ./internal/tickets/ -run TestApplyAnchorLifecycle`
Expected: FAIL — undefined: `applyAnchorLifecycle`.

- [ ] **Step 3: Write the implementation**

Append to `internal/tickets/recurrence.go`:

```go
// applyAnchorLifecycle maintains the start_time_anchor and due_date_anchor
// fields on `merged` according to the rules in the spec. Must be called
// after merging user input but before validateTicket and any recurrence
// shift. `old` is the ticket as loaded from the DB. `merged` is what the
// user is asking us to write.
func applyAnchorLifecycle(old, merged *Ticket) {
	mergedHasRecurrence := merged.RecurrenceCount != nil
	oldHadRecurrence := old.RecurrenceCount != nil

	if !mergedHasRecurrence {
		merged.StartTimeAnchor = nil
		merged.DueDateAnchor = nil

		return
	}

	if !oldHadRecurrence {
		merged.StartTimeAnchor = clonePtr(merged.StartTime)
		merged.DueDateAnchor = clonePtr(merged.DueDate)

		return
	}

	// Recurrence active in both old and merged. Re-anchor on retarget; else
	// preserve the existing anchors.
	if merged.StartTime == nil {
		merged.StartTimeAnchor = nil
	} else if !timeEqualPtr(old.StartTime, merged.StartTime) {
		merged.StartTimeAnchor = clonePtr(merged.StartTime)
	} else {
		merged.StartTimeAnchor = clonePtr(old.StartTimeAnchor)
	}

	if merged.DueDate == nil {
		merged.DueDateAnchor = nil
	} else if !timeEqualPtr(old.DueDate, merged.DueDate) {
		merged.DueDateAnchor = clonePtr(merged.DueDate)
	} else {
		merged.DueDateAnchor = clonePtr(old.DueDateAnchor)
	}
}

func clonePtr(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}

	v := *t

	return &v
}

func timeEqualPtr(a, b *time.Time) bool {
	if a == nil || b == nil {
		return a == b
	}

	return a.Equal(*b)
}
```

- [ ] **Step 4: Run, expect pass**

Run: `cd /home/matt/codes/src/sr.ht/mr_mattr/slowmonster && go test -race ./internal/tickets/`
Expected: PASS — all recurrence and validation tests.

- [ ] **Step 5: Commit**

```bash
git add internal/tickets/recurrence.go internal/tickets/recurrence_test.go
git -c include.path=$HOME/.config/codetyper/gitconfig commit -m "add anchor lifecycle helper"
```

---

## Task 6: applyRecurrence pure function

**Files:**
- Modify: `internal/tickets/recurrence.go` (append)
- Modify: `internal/tickets/recurrence_test.go` (append)

`applyRecurrence` shifts `start_time` / `due_date` and clears completed/priority/order, given a fixed `now`. It assumes the caller has already determined the recurrence trigger fires.

- [ ] **Step 1: Append the failing test**

Append to `internal/tickets/recurrence_test.go`:

```go
func TestApplyRecurrence(t *testing.T) {
	t.Parallel()

	int64p := func(i int64) *int64 { return &i }
	strp := func(s string) *string { return &s }
	timep := func(tt time.Time) *time.Time { return &tt }

	t.Run("daily start-only ticket advances to first future day and clears state", func(t *testing.T) {
		t.Parallel()

		anchor := time.Date(2025, time.January, 1, 9, 0, 0, 0, time.UTC)
		now := time.Date(2025, time.January, 5, 9, 0, 1, 0, time.UTC) // strictly past 9:00 on Jan 5

		ticket := Ticket{
			StartTime:       timep(anchor),
			StartTimeAnchor: timep(anchor),
			RecurrenceCount: int64p(1),
			RecurrenceUnit:  strp("day"),
			CompletedAt:     timep(now),
			Priority:        int64p(3),
			Order:           float64p(1.5),
		}

		applyRecurrence(&ticket, now)

		if ticket.StartTime == nil || !ticket.StartTime.Equal(time.Date(2025, time.January, 6, 9, 0, 0, 0, time.UTC)) {
			t.Errorf("StartTime: got %v, want 2025-01-06 09:00", ticket.StartTime)
		}

		if !ticket.StartTimeAnchor.Equal(anchor) {
			t.Errorf("StartTimeAnchor changed: %v", ticket.StartTimeAnchor)
		}

		if ticket.CompletedAt != nil {
			t.Errorf("CompletedAt not cleared: %v", ticket.CompletedAt)
		}

		if ticket.Priority != nil {
			t.Errorf("Priority not cleared: %v", *ticket.Priority)
		}

		if ticket.Order != nil {
			t.Errorf("Order not cleared: %v", *ticket.Order)
		}
	})

	t.Run("monthly sticky day-of-month: Jan 30 -> Feb 28 -> Mar 30", func(t *testing.T) {
		t.Parallel()

		anchor := time.Date(2025, time.January, 30, 0, 0, 0, 0, time.UTC)

		// First completion on Feb 1.
		first := Ticket{
			StartTime:       timep(anchor),
			StartTimeAnchor: timep(anchor),
			RecurrenceCount: int64p(1),
			RecurrenceUnit:  strp("month"),
			CompletedAt:     timep(time.Date(2025, time.February, 1, 0, 0, 0, 0, time.UTC)),
		}
		applyRecurrence(&first, time.Date(2025, time.February, 1, 0, 0, 0, 0, time.UTC))

		want1 := time.Date(2025, time.February, 28, 0, 0, 0, 0, time.UTC)
		if !first.StartTime.Equal(want1) {
			t.Errorf("first cycle: got %v, want %v", first.StartTime, want1)
		}

		if !first.StartTimeAnchor.Equal(anchor) {
			t.Errorf("first cycle anchor changed: %v", first.StartTimeAnchor)
		}

		// Second completion on Mar 1 — anchor is still Jan 30.
		second := Ticket{
			StartTime:       timep(want1),
			StartTimeAnchor: timep(anchor),
			RecurrenceCount: int64p(1),
			RecurrenceUnit:  strp("month"),
			CompletedAt:     timep(time.Date(2025, time.March, 1, 0, 0, 0, 0, time.UTC)),
		}
		applyRecurrence(&second, time.Date(2025, time.March, 1, 0, 0, 0, 0, time.UTC))

		want2 := time.Date(2025, time.March, 30, 0, 0, 0, 0, time.UTC)
		if !second.StartTime.Equal(want2) {
			t.Errorf("second cycle: got %v, want %v", second.StartTime, want2)
		}
	})

	t.Run("yearly Feb 29 leap-to-non-leap clamps to Feb 28", func(t *testing.T) {
		t.Parallel()

		anchor := time.Date(2024, time.February, 29, 0, 0, 0, 0, time.UTC)

		ticket := Ticket{
			StartTime:       timep(anchor),
			StartTimeAnchor: timep(anchor),
			RecurrenceCount: int64p(1),
			RecurrenceUnit:  strp("year"),
			CompletedAt:     timep(time.Date(2024, time.March, 1, 0, 0, 0, 0, time.UTC)),
		}
		applyRecurrence(&ticket, time.Date(2024, time.March, 1, 0, 0, 0, 0, time.UTC))

		want := time.Date(2025, time.February, 28, 0, 0, 0, 0, time.UTC)
		if !ticket.StartTime.Equal(want) {
			t.Errorf("got %v, want %v", ticket.StartTime, want)
		}
	})

	t.Run("both fields advance by the same N preserving relative gap", func(t *testing.T) {
		t.Parallel()

		startAnchor := time.Date(2025, time.January, 1, 0, 0, 0, 0, time.UTC)
		dueAnchor := time.Date(2025, time.January, 16, 0, 0, 0, 0, time.UTC)
		now := time.Date(2025, time.January, 20, 0, 0, 0, 0, time.UTC)

		ticket := Ticket{
			StartTime:       timep(startAnchor),
			StartTimeAnchor: timep(startAnchor),
			DueDate:         timep(dueAnchor),
			DueDateAnchor:   timep(dueAnchor),
			RecurrenceCount: int64p(1),
			RecurrenceUnit:  strp("week"),
			CompletedAt:     timep(now),
		}
		applyRecurrence(&ticket, now)

		// Start needs N=3 (Jan 22) to be > Jan 20; due is fine at N=1 (Jan 23).
		// We pick the larger N=3, so both advance by 3 weeks.
		wantStart := time.Date(2025, time.January, 22, 0, 0, 0, 0, time.UTC)
		wantDue := time.Date(2025, time.February, 6, 0, 0, 0, 0, time.UTC)

		if !ticket.StartTime.Equal(wantStart) {
			t.Errorf("StartTime: got %v, want %v", ticket.StartTime, wantStart)
		}

		if !ticket.DueDate.Equal(wantDue) {
			t.Errorf("DueDate: got %v, want %v", ticket.DueDate, wantDue)
		}

		// Relative gap was 15 days; should still be 15 days.
		gap := ticket.DueDate.Sub(*ticket.StartTime)
		if gap != 15*24*time.Hour {
			t.Errorf("gap: got %v, want 15d", gap)
		}
	})

	t.Run("due-only ticket advances due, leaves start nil", func(t *testing.T) {
		t.Parallel()

		anchor := time.Date(2025, time.January, 1, 0, 0, 0, 0, time.UTC)
		now := time.Date(2025, time.January, 5, 0, 0, 0, 0, time.UTC)

		ticket := Ticket{
			DueDate:         timep(anchor),
			DueDateAnchor:   timep(anchor),
			RecurrenceCount: int64p(1),
			RecurrenceUnit:  strp("day"),
			CompletedAt:     timep(now),
		}
		applyRecurrence(&ticket, now)

		if ticket.StartTime != nil {
			t.Errorf("StartTime should stay nil, got %v", ticket.StartTime)
		}

		want := time.Date(2025, time.January, 6, 0, 0, 0, 0, time.UTC)
		if !ticket.DueDate.Equal(want) {
			t.Errorf("DueDate: got %v, want %v", ticket.DueDate, want)
		}
	})
}

func float64p(f float64) *float64 { return &f }
```

- [ ] **Step 2: Run, expect failure**

Run: `cd /home/matt/codes/src/sr.ht/mr_mattr/slowmonster && go test -race ./internal/tickets/ -run TestApplyRecurrence`
Expected: FAIL — undefined: `applyRecurrence`.

- [ ] **Step 3: Write the implementation**

Append to `internal/tickets/recurrence.go`:

```go
// applyRecurrence shifts start_time / due_date forward to the next future
// occurrence relative to `now`, then clears completed_at, priority, and
// order. Anchors are not touched. Caller must have already verified the
// trigger fires (old.CompletedAt nil, merged.CompletedAt non-nil, recurrence
// set).
func applyRecurrence(t *Ticket, now time.Time) {
	if t.RecurrenceCount == nil || t.RecurrenceUnit == nil {
		return
	}

	count := *t.RecurrenceCount
	unit := *t.RecurrenceUnit

	for n := int64(1); ; n++ {
		startOK := t.StartTimeAnchor == nil || advance(*t.StartTimeAnchor, n, count, unit).After(now)
		dueOK := t.DueDateAnchor == nil || advance(*t.DueDateAnchor, n, count, unit).After(now)

		if startOK && dueOK {
			if t.StartTimeAnchor != nil {
				next := advance(*t.StartTimeAnchor, n, count, unit)
				t.StartTime = &next
			}

			if t.DueDateAnchor != nil {
				next := advance(*t.DueDateAnchor, n, count, unit)
				t.DueDate = &next
			}

			break
		}
	}

	t.CompletedAt = nil
	t.Priority = nil
	t.Order = nil
}
```

- [ ] **Step 4: Run, expect pass**

Run: `cd /home/matt/codes/src/sr.ht/mr_mattr/slowmonster && go test -race ./internal/tickets/`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/tickets/recurrence.go internal/tickets/recurrence_test.go
git -c include.path=$HOME/.config/codetyper/gitconfig commit -m "add applyRecurrence helper"
```

---

## Task 7: Wire validation + anchor lifecycle into CreateTicket

**Files:**
- Modify: `internal/tickets/ticket.go`

- [ ] **Step 1: Update CreateTicket**

In `internal/tickets/ticket.go`, replace `CreateTicket` (the entire function, currently lines 130-157) with:

```go
// CreateTicket adds a ticket record to the database.
func CreateTicket(ctx context.Context, userID uuid.UUID, ticket *Ticket) (*Ticket, error) {
	ticket.UserID = userID
	ticket.ID = uuid.Must(uuid.NewV7())

	// On create, treat "old" as an empty ticket — recurrence going from
	// nil to set is an "add", which snapshots anchors from the current
	// start_time / due_date.
	applyAnchorLifecycle(&Ticket{}, ticket)

	if err := validateTicket(ticket); err != nil {
		return &Ticket{}, fmt.Errorf("invalid ticket: %w", err)
	}

	err := database.Pool.QueryRow(ctx,
		`INSERT INTO tickets (id, user_id, description, notes, closed_at, completed_at, days_in_week, priority, "order", parent_id, start_time, due_date, recurrence_count, recurrence_unit, start_time_anchor, due_date_anchor) VALUES (@id, @user_id, @description, @notes, @closed_at, @completed_at, @days_in_week, @priority, @order, @parent_id, @start_time, @due_date, @recurrence_count, @recurrence_unit, @start_time_anchor, @due_date_anchor) RETURNING created_at, updated_at`,
		pgx.NamedArgs{
			"id":                ticket.ID,
			"user_id":           ticket.UserID,
			"description":       ticket.Description,
			"notes":             ticket.Notes,
			"closed_at":         ticket.ClosedAt,
			"completed_at":      ticket.CompletedAt,
			"days_in_week":      ticket.DaysInWeek,
			"priority":          ticket.Priority,
			"order":             ticket.Order,
			"parent_id":         ticket.ParentID,
			"start_time":        ticket.StartTime,
			"due_date":          ticket.DueDate,
			"recurrence_count":  ticket.RecurrenceCount,
			"recurrence_unit":   ticket.RecurrenceUnit,
			"start_time_anchor": ticket.StartTimeAnchor,
			"due_date_anchor":   ticket.DueDateAnchor,
		},
	).Scan(&ticket.CreatedAt, &ticket.UpdatedAt)
	if err != nil {
		return &Ticket{}, fmt.Errorf("failed to insert new ticket record: %w", err)
	}

	return ticket, nil
}
```

- [ ] **Step 2: Build to verify**

Run: `cd /home/matt/codes/src/sr.ht/mr_mattr/slowmonster && go build ./...`
Expected: success.

- [ ] **Step 3: Commit**

```bash
git add internal/tickets/ticket.go
git -c include.path=$HOME/.config/codetyper/gitconfig commit -m "wire validation and anchor lifecycle into CreateTicket"
```

---

## Task 8: Wire validation + anchor lifecycle + recurrence into UpdateTicket

**Files:**
- Modify: `internal/tickets/ticket.go`

- [ ] **Step 1: Update UpdateTicket**

In `internal/tickets/ticket.go`, replace `UpdateTicket` (the entire function, currently lines 159-215) with:

```go
// UpdateTicket updates a ticket record in the database.
func UpdateTicket(ctx context.Context, userID uuid.UUID, ticket *Ticket) (*Ticket, error) {
	ticket.UserID = userID

	rows, err := database.Pool.Query(ctx,
		`SELECT `+ticketColumns+` FROM tickets WHERE id = @id AND user_id = @user_id`,
		pgx.NamedArgs{
			"id":      ticket.ID,
			"user_id": ticket.UserID,
		})
	if err != nil {
		return &Ticket{}, fmt.Errorf("failed to find ticket record to update: %w", err)
	}

	oldTicket, err := pgx.CollectOneRow(rows, pgx.RowToStructByName[Ticket])
	if err != nil {
		return &Ticket{}, fmt.Errorf("failed to find ticket record to update: %w", err)
	}

	newTicket := mergeTicket(&oldTicket, ticket)
	newTicket.UserID = userID

	if newTicket.ParentID != nil {
		isCycle, cycleErr := isAncestor(ctx, newTicket.ID, *newTicket.ParentID)
		if cycleErr != nil {
			return &Ticket{}, fmt.Errorf("checking for cycles: %w", cycleErr)
		}

		if isCycle {
			return &Ticket{}, ErrCycleDetected
		}
	}

	applyAnchorLifecycle(&oldTicket, newTicket)

	if oldTicket.CompletedAt == nil && newTicket.CompletedAt != nil && newTicket.RecurrenceCount != nil {
		applyRecurrence(newTicket, time.Now())
	}

	if err := validateTicket(newTicket); err != nil {
		return &Ticket{}, fmt.Errorf("invalid ticket: %w", err)
	}

	err = database.Pool.QueryRow(ctx,
		`UPDATE tickets SET description = @description, notes = @notes, closed_at = @closed_at, completed_at = @completed_at, days_in_week = @days_in_week, priority = @priority, "order" = @order, parent_id = @parent_id, start_time = @start_time, due_date = @due_date, recurrence_count = @recurrence_count, recurrence_unit = @recurrence_unit, start_time_anchor = @start_time_anchor, due_date_anchor = @due_date_anchor WHERE user_id = @user_id AND id = @id RETURNING updated_at`,
		pgx.NamedArgs{
			"description":       newTicket.Description,
			"notes":             newTicket.Notes,
			"closed_at":         newTicket.ClosedAt,
			"completed_at":      newTicket.CompletedAt,
			"days_in_week":      newTicket.DaysInWeek,
			"priority":          newTicket.Priority,
			"order":             newTicket.Order,
			"parent_id":         newTicket.ParentID,
			"start_time":        newTicket.StartTime,
			"due_date":          newTicket.DueDate,
			"recurrence_count":  newTicket.RecurrenceCount,
			"recurrence_unit":   newTicket.RecurrenceUnit,
			"start_time_anchor": newTicket.StartTimeAnchor,
			"due_date_anchor":   newTicket.DueDateAnchor,
			"user_id":           newTicket.UserID,
			"id":                newTicket.ID,
		}).Scan(&newTicket.UpdatedAt)
	if err != nil {
		return &Ticket{}, fmt.Errorf("failed to update ticket record: %w", err)
	}

	slog.DebugContext(ctx, "ticket updated", "id", newTicket.ID)

	return newTicket, nil
}
```

- [ ] **Step 2: Build and run unit tests**

Run: `cd /home/matt/codes/src/sr.ht/mr_mattr/slowmonster && go build ./... && go test -race ./internal/tickets/`
Expected: success + all unit tests pass.

- [ ] **Step 3: Commit**

```bash
git add internal/tickets/ticket.go
git -c include.path=$HOME/.config/codetyper/gitconfig commit -m "wire recurrence trigger into UpdateTicket"
```

---

## Task 9: gRPC proto + handler conversions

**Files:**
- Modify: `api/ticket.proto`
- Regenerate: `api/ticket.pb.go`, `api/ticket_grpc.pb.go`
- Modify: `api/ticket_handler.go`
- Modify: `api/ticket_handler_test.go`

- [ ] **Step 1: Update proto**

In `api/ticket.proto`, replace the `Ticket` message (lines 12-26) with:

```proto
message Ticket {
  string id = 1;
  string description = 2;
  optional int64 closed_at = 3;
  double days_in_week = 4;
  optional int64 priority = 5;
  optional string parent_id = 6;
  optional int64 start_time = 7;
  optional int64 due_date = 8;
  string notes = 9;
  int64 created_at = 10;
  int64 updated_at = 11;
  optional double order = 12;
  optional int64 completed_at = 13;
  optional int64 recurrence_count = 14;
  optional string recurrence_unit = 15;
  optional int64 start_time_anchor = 16;
  optional int64 due_date_anchor = 17;
}
```

- [ ] **Step 2: Regenerate protobuf**

Run: `cd /home/matt/codes/src/sr.ht/mr_mattr/slowmonster && just generate`
Expected: success; `api/ticket.pb.go` and `api/ticket_grpc.pb.go` updated.

- [ ] **Step 3: Update aToTicket / ticketToA**

In `api/ticket_handler.go`, replace `aToTicket` (lines 86-140) with:

```go
func aToTicket(a *Ticket) (*tickets.Ticket, error) {
	var id uuid.UUID

	if a.GetId() != "" {
		var err error

		id, err = uuid.Parse(a.GetId())
		if err != nil {
			return nil, fmt.Errorf("parsing ticket id: %w", err)
		}
	}

	var parentID *uuid.UUID

	if a.ParentId != nil {
		p, err := uuid.Parse(*a.ParentId)
		if err != nil {
			return nil, fmt.Errorf("parsing parent id: %w", err)
		}

		parentID = &p
	}

	t := &tickets.Ticket{
		ID:              id,
		Description:     a.GetDescription(),
		Notes:           a.GetNotes(),
		DaysInWeek:      float32(a.GetDaysInWeek()),
		Priority:        a.Priority,
		ParentID:        parentID,
		Order:           a.Order,
		RecurrenceCount: a.RecurrenceCount,
		RecurrenceUnit:  a.RecurrenceUnit,
	}

	if a.ClosedAt != nil {
		c := time.Unix(0, a.GetClosedAt())
		t.ClosedAt = &c
	}

	if a.CompletedAt != nil {
		c := time.Unix(0, a.GetCompletedAt())
		t.CompletedAt = &c
	}

	if a.StartTime != nil {
		st := time.Unix(0, a.GetStartTime())
		t.StartTime = &st
	}

	if a.DueDate != nil {
		dd := time.Unix(0, a.GetDueDate())
		t.DueDate = &dd
	}

	if a.StartTimeAnchor != nil {
		sta := time.Unix(0, a.GetStartTimeAnchor())
		t.StartTimeAnchor = &sta
	}

	if a.DueDateAnchor != nil {
		dda := time.Unix(0, a.GetDueDateAnchor())
		t.DueDateAnchor = &dda
	}

	return t, nil
}
```

And replace `ticketToA` (lines 142-180) with:

```go
func ticketToA(t *tickets.Ticket) *Ticket {
	a := &Ticket{
		Id:              t.ID.String(),
		Description:     t.Description,
		Notes:           t.Notes,
		DaysInWeek:      float64(t.DaysInWeek),
		Priority:        t.Priority,
		CreatedAt:       t.CreatedAt.UnixNano(),
		UpdatedAt:       t.UpdatedAt.UnixNano(),
		Order:           t.Order,
		RecurrenceCount: t.RecurrenceCount,
		RecurrenceUnit:  t.RecurrenceUnit,
	}

	if t.ParentID != nil {
		s := t.ParentID.String()
		a.ParentId = &s
	}

	if t.ClosedAt != nil {
		closedAt := t.ClosedAt.UnixNano()
		a.ClosedAt = &closedAt
	}

	if t.CompletedAt != nil {
		completedAt := t.CompletedAt.UnixNano()
		a.CompletedAt = &completedAt
	}

	if t.StartTime != nil {
		st := t.StartTime.UnixNano()
		a.StartTime = &st
	}

	if t.DueDate != nil {
		dd := t.DueDate.UnixNano()
		a.DueDate = &dd
	}

	if t.StartTimeAnchor != nil {
		sta := t.StartTimeAnchor.UnixNano()
		a.StartTimeAnchor = &sta
	}

	if t.DueDateAnchor != nil {
		dda := t.DueDateAnchor.UnixNano()
		a.DueDateAnchor = &dda
	}

	return a
}
```

- [ ] **Step 4: Add a round-trip test**

In `api/ticket_handler_test.go`, scroll to the `TestAToTicket` table (insert a new test case). Add this case to the `tests` slice (place it after the existing "ticket with parent" case):

```go
{
	name: "ticket with recurrence and anchors",
	input: &Ticket{
		Id:              "00000000-0000-0000-0000-000000000005",
		Description:     "Recurring ticket",
		StartTime:       int64Ptr(time.Date(2025, time.January, 30, 0, 0, 0, 0, time.UTC).UnixNano()),
		StartTimeAnchor: int64Ptr(time.Date(2025, time.January, 30, 0, 0, 0, 0, time.UTC).UnixNano()),
		RecurrenceCount: int64Ptr(1),
		RecurrenceUnit:  strPtr("month"),
	},
	expected: &tickets.Ticket{
		ID:              uuid.MustParse("00000000-0000-0000-0000-000000000005"),
		Description:     "Recurring ticket",
		StartTime:       timePtr(time.Date(2025, time.January, 30, 0, 0, 0, 0, time.UTC)),
		StartTimeAnchor: timePtr(time.Date(2025, time.January, 30, 0, 0, 0, 0, time.UTC)),
		RecurrenceCount: int64Ptr(1),
		RecurrenceUnit:  strPtr("month"),
	},
},
```

> If `timePtr` doesn't exist in the test file, add it next to the other helpers (`int64Ptr`, `strPtr`, `uuidPtr`):
>
> ```go
> func timePtr(t time.Time) *time.Time { return &t }
> ```

- [ ] **Step 5: Run tests**

Run: `cd /home/matt/codes/src/sr.ht/mr_mattr/slowmonster && go test -race ./api/`
Expected: PASS, including new round-trip case.

- [ ] **Step 6: Commit**

```bash
git add api/ticket.proto api/ticket.pb.go api/ticket_grpc.pb.go api/ticket_handler.go api/ticket_handler_test.go
git -c include.path=$HOME/.config/codetyper/gitconfig commit -m "add recurrence fields to grpc ticket message"
```

---

## Task 10: slowmo/tickets struct + AToTicket

**Files:**
- Modify: `slowmo/tickets/ticket.go`

- [ ] **Step 1: Add fields to slowmo Ticket struct**

In `slowmo/tickets/ticket.go`, replace the `Ticket` struct (lines 12-25) with:

```go
// Ticket is an activity that a user can log time or amounts against
type Ticket struct {
	ClosedAt        *time.Time `json:"closed_at"`
	CompletedAt     *time.Time `json:"completed_at"`
	StartTime       *time.Time `json:"start_time"`
	DueDate         *time.Time `json:"due_date"`
	StartTimeAnchor *time.Time `json:"start_time_anchor"`
	DueDateAnchor   *time.Time `json:"due_date_anchor"`
	ParentID        *string    `json:"parent_id"`
	Description     string     `json:"description"`
	Notes           string     `json:"notes"`
	ID              string     `json:"id"`
	RecurrenceUnit  *string    `json:"recurrence_unit"`
	Priority        *int64     `json:"priority"`
	RecurrenceCount *int64     `json:"recurrence_count"`
	Order           *float64   `json:"order"`
	DaysInWeek      float32    `json:"days_in_week"`
}
```

- [ ] **Step 2: Update AToTicket**

In `slowmo/tickets/ticket.go`, replace `AToTicket` (lines 89-121) with:

```go
func AToTicket(a *api.Ticket) Ticket {
	t := Ticket{
		ID:              a.GetId(),
		Description:     a.GetDescription(),
		Notes:           a.GetNotes(),
		DaysInWeek:      float32(a.GetDaysInWeek()),
		Priority:        a.Priority,
		Order:           a.Order,
		ParentID:        a.ParentId,
		RecurrenceCount: a.RecurrenceCount,
		RecurrenceUnit:  a.RecurrenceUnit,
	}

	if a.ClosedAt != nil {
		c := time.Unix(0, a.GetClosedAt())
		t.ClosedAt = &c
	}

	if a.CompletedAt != nil {
		c := time.Unix(0, a.GetCompletedAt())
		t.CompletedAt = &c
	}

	if a.StartTime != nil {
		st := time.Unix(0, a.GetStartTime())
		t.StartTime = &st
	}

	if a.DueDate != nil {
		dd := time.Unix(0, a.GetDueDate())
		t.DueDate = &dd
	}

	if a.StartTimeAnchor != nil {
		sta := time.Unix(0, a.GetStartTimeAnchor())
		t.StartTimeAnchor = &sta
	}

	if a.DueDateAnchor != nil {
		dda := time.Unix(0, a.GetDueDateAnchor())
		t.DueDateAnchor = &dda
	}

	return t
}
```

- [ ] **Step 3: Build to verify**

Run: `cd /home/matt/codes/src/sr.ht/mr_mattr/slowmonster && go build ./...`
Expected: success.

- [ ] **Step 4: Commit**

```bash
git add slowmo/tickets/ticket.go
git -c include.path=$HOME/.config/codetyper/gitconfig commit -m "add recurrence fields to slowmo ticket struct"
```

---

## Task 11: FileTicket recurrence + sync round-trip

**Files:**
- Modify: `slowmo/sync/marshal.go`
- Modify: `slowmo/sync/marshal_test.go`

- [ ] **Step 1: Add fields to FileTicket**

In `slowmo/sync/marshal.go`, replace the `FileTicket` struct (lines 17-32) with:

```go
// FileTicket is the YAML representation of a ticket stored on the filesystem.
type FileTicket struct {
	ID              string                   `yaml:"id"`
	Description     string                   `yaml:"description"`
	Notes           string                   `yaml:"notes"`
	StartTime       string                   `yaml:"start_time"`
	DueDate         string                   `yaml:"due_date"`
	ClosedAt        string                   `yaml:"closed_at"`
	CompletedAt     string                   `yaml:"completed_at"`
	RecurrenceUnit  string                   `yaml:"recurrence_unit,omitempty"`
	Priority        *int64                   `yaml:"priority"`
	RecurrenceCount *int64                   `yaml:"recurrence_count,omitempty"`
	DaysInWeek      float32                  `yaml:"days_in_week"`
	ChildTickets    []string                 `yaml:"child_tickets"`
	Times           []tickets.EditableTime   `yaml:"times"`
	Amounts         []tickets.EditableAmount `yaml:"amounts"`
	LastSynced      string                   `yaml:"last_synced,omitempty"`
	SyncErrors      []string                 `yaml:"sync_errors,omitempty"`
}
```

- [ ] **Step 2: Update apiToFileTicket**

In `slowmo/sync/marshal.go`, replace `apiToFileTicket` (lines 129-143) with:

```go
func apiToFileTicket(t *api.Ticket, loc *time.Location) FileTicket {
	internal := tickets.AToTicket(t)

	ft := FileTicket{
		ID:              ShortID(t.GetId()),
		Description:     internal.Description,
		Notes:           "./notes.slowmo.md",
		Priority:        internal.Priority,
		DaysInWeek:      internal.DaysInWeek,
		StartTime:       tickets.OptionalTimeStr(internal.StartTime, loc),
		DueDate:         tickets.OptionalTimeStr(internal.DueDate, loc),
		ClosedAt:        tickets.OptionalTimeStr(internal.ClosedAt, loc),
		CompletedAt:     tickets.OptionalTimeStr(internal.CompletedAt, loc),
		RecurrenceCount: internal.RecurrenceCount,
	}

	if internal.RecurrenceUnit != nil {
		ft.RecurrenceUnit = *internal.RecurrenceUnit
	}

	return ft
}
```

- [ ] **Step 3: Update FileTicketToAPI**

In `slowmo/sync/marshal.go`, replace `FileTicketToAPI` (lines 100-127) with:

```go
// FileTicketToAPI builds an api.Ticket from a FileTicket and full UUID.
func FileTicketToAPI(ft *FileTicket, fullID string, parentFullID *string, loc *time.Location) *api.Ticket {
	t := &api.Ticket{
		Id:          fullID,
		Description: ft.Description,
		Priority:    ft.Priority,
		DaysInWeek:  float64(ft.DaysInWeek),
		ParentId:    parentFullID,
	}

	setOptionalNanos := func(field string, target **int64) {
		if field == "" {
			return
		}

		parsed, err := time.ParseInLocation(display.EditFormat, field, loc)
		if err == nil {
			ns := parsed.UnixNano()
			*target = &ns
		}
	}

	setOptionalNanos(ft.StartTime, &t.StartTime)
	setOptionalNanos(ft.DueDate, &t.DueDate)
	setOptionalNanos(ft.ClosedAt, &t.ClosedAt)
	setOptionalNanos(ft.CompletedAt, &t.CompletedAt)

	if ft.RecurrenceCount != nil {
		t.RecurrenceCount = ft.RecurrenceCount
	}

	if ft.RecurrenceUnit != "" {
		unit := ft.RecurrenceUnit
		t.RecurrenceUnit = &unit
	}

	return t
}
```

- [ ] **Step 4: Extend validateFileTicket**

In `slowmo/sync/marshal.go`, replace `validateFileTicket` (lines 183-228) with:

```go
func validateFileTicket(ft *FileTicket, loc *time.Location) error {
	if strings.TrimSpace(ft.Description) == "" {
		return fmt.Errorf("description must not be empty")
	}

	if ft.DaysInWeek < 0 || ft.DaysInWeek > 7 {
		return fmt.Errorf("days_in_week must be between 0 and 7")
	}

	timeFields := []struct {
		value string
		name  string
	}{
		{ft.StartTime, "start_time"},
		{ft.DueDate, "due_date"},
		{ft.ClosedAt, "closed_at"},
		{ft.CompletedAt, "completed_at"},
	}

	for _, f := range timeFields {
		if f.value == "" {
			continue
		}

		if _, err := time.ParseInLocation(display.EditFormat, f.value, loc); err != nil {
			return fmt.Errorf("invalid %s %q: %w", f.name, f.value, err)
		}
	}

	if ft.StartTime != "" && ft.DueDate != "" {
		st, _ := time.ParseInLocation(display.EditFormat, ft.StartTime, loc)
		dd, _ := time.ParseInLocation(display.EditFormat, ft.DueDate, loc)

		if !dd.After(st) {
			return fmt.Errorf("due_date must be after start_time")
		}
	}

	if err := validateFileRecurrence(ft); err != nil {
		return err
	}

	for _, entry := range ft.ChildTickets {
		if !IsChildPath(ChildPathFromEntry(entry)) && strings.TrimSpace(entry) == "" {
			return fmt.Errorf("child ticket entries must not be empty")
		}
	}

	return nil
}

func validateFileRecurrence(ft *FileTicket) error {
	hasCount := ft.RecurrenceCount != nil
	hasUnit := ft.RecurrenceUnit != ""

	if hasCount != hasUnit {
		return fmt.Errorf("recurrence_count and recurrence_unit must be set together")
	}

	if !hasCount {
		return nil
	}

	if *ft.RecurrenceCount < 1 {
		return fmt.Errorf("recurrence_count must be at least 1")
	}

	switch ft.RecurrenceUnit {
	case "day", "week", "month", "year":
	default:
		return fmt.Errorf("recurrence_unit must be one of: day, week, month, year")
	}

	if ft.StartTime == "" && ft.DueDate == "" {
		return fmt.Errorf("recurring tickets require start_time or due_date")
	}

	return nil
}
```

- [ ] **Step 5: Add round-trip + validation tests**

Append to `slowmo/sync/marshal_test.go`:

```go
func TestFileTicketRecurrenceRoundTrip(t *testing.T) {
	loc := time.UTC

	count := int64(2)
	t1 := time.Date(2025, time.January, 30, 9, 0, 0, 0, loc).UnixNano()

	apiT := &api.Ticket{
		Id:              "00000000-0000-0000-0000-000000000077",
		Description:     "rent",
		StartTime:       &t1,
		RecurrenceCount: &count,
		RecurrenceUnit:  strPtr("month"),
		StartTimeAnchor: &t1,
	}

	ft := apiToFileTicket(apiT, loc)

	if ft.RecurrenceCount == nil || *ft.RecurrenceCount != 2 {
		t.Errorf("RecurrenceCount: got %v, want 2", ft.RecurrenceCount)
	}

	if ft.RecurrenceUnit != "month" {
		t.Errorf("RecurrenceUnit: got %q, want %q", ft.RecurrenceUnit, "month")
	}

	// Anchors must NOT be marshaled into FileTicket — server-owned.
	// (FileTicket has no anchor fields; this assertion is a structural
	// sanity check that nothing leaked in.)
	out, err := MarshalFileTicket(apiT, nil, nil, nil, loc)
	if err != nil {
		t.Fatalf("MarshalFileTicket: %v", err)
	}

	if strings.Contains(string(out), "anchor") {
		t.Errorf("anchor fields leaked into YAML output:\n%s", string(out))
	}

	// Round-trip back into an api.Ticket.
	roundTrip := FileTicketToAPI(&ft, apiT.Id, nil, loc)

	if roundTrip.RecurrenceCount == nil || *roundTrip.RecurrenceCount != 2 {
		t.Errorf("round-trip RecurrenceCount: got %v, want 2", roundTrip.RecurrenceCount)
	}

	if roundTrip.RecurrenceUnit == nil || *roundTrip.RecurrenceUnit != "month" {
		t.Errorf("round-trip RecurrenceUnit: got %v, want \"month\"", roundTrip.RecurrenceUnit)
	}
}

func TestValidateFileRecurrence(t *testing.T) {
	loc := time.UTC

	count := int64(1)
	zero := int64(0)
	t1 := time.Date(2025, time.January, 1, 0, 0, 0, 0, loc).Format(display.EditFormat)

	tests := []struct {
		name    string
		ft      FileTicket
		wantErr bool
	}{
		{
			name:    "no recurrence is fine",
			ft:      FileTicket{Description: "ok"},
			wantErr: false,
		},
		{
			name: "recurrence count without unit fails",
			ft: FileTicket{
				Description:     "x",
				RecurrenceCount: &count,
				StartTime:       t1,
			},
			wantErr: true,
		},
		{
			name: "recurrence unit without count fails",
			ft: FileTicket{
				Description:    "x",
				RecurrenceUnit: "week",
				StartTime:      t1,
			},
			wantErr: true,
		},
		{
			name: "recurrence count zero fails",
			ft: FileTicket{
				Description:     "x",
				RecurrenceCount: &zero,
				RecurrenceUnit:  "day",
				StartTime:       t1,
			},
			wantErr: true,
		},
		{
			name: "bad unit fails",
			ft: FileTicket{
				Description:     "x",
				RecurrenceCount: &count,
				RecurrenceUnit:  "fortnight",
				StartTime:       t1,
			},
			wantErr: true,
		},
		{
			name: "no anchor fails",
			ft: FileTicket{
				Description:     "x",
				RecurrenceCount: &count,
				RecurrenceUnit:  "day",
			},
			wantErr: true,
		},
		{
			name: "valid recurrence with start_time passes",
			ft: FileTicket{
				Description:     "x",
				RecurrenceCount: &count,
				RecurrenceUnit:  "day",
				StartTime:       t1,
			},
			wantErr: false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := validateFileTicket(&tc.ft, loc)
			if (err != nil) != tc.wantErr {
				t.Errorf("got err=%v, wantErr=%v", err, tc.wantErr)
			}
		})
	}
}

func strPtr(s string) *string { return &s }
```

> If `strPtr` already exists in the test file, omit the helper definition.

Also ensure `marshal_test.go` imports: `"git.sr.ht/~mr_mattr/slowmonster/api"` and `"git.sr.ht/~mr_mattr/slowmonster/slowmo/display"` if not already.

- [ ] **Step 6: Run tests**

Run: `cd /home/matt/codes/src/sr.ht/mr_mattr/slowmonster && go test -race ./slowmo/sync/`
Expected: PASS.

- [ ] **Step 7: Commit**

```bash
git add slowmo/sync/marshal.go slowmo/sync/marshal_test.go
git -c include.path=$HOME/.config/codetyper/gitconfig commit -m "add recurrence to yaml sync round-trip"
```

---

## Task 12: Web form template

**Files:**
- Modify: `web/templates/ticket_form.html`

- [ ] **Step 1: Add inputs to the form**

- [ ] **Step 1: Register two new template helpers**

In `web/funcs.go`, add two entries to the existing `template.FuncMap` returned by `templateFuncs()`. Place them after `formatDateInput` (around line 48):

```go
		"formatDateTimeInput": func(t *time.Time) string {
			if t == nil {
				return ""
			}

			return t.Format("2006-01-02T15:04")
		},
		"deref": func(s *string) string {
			if s == nil {
				return ""
			}

			return *s
		},
```

- [ ] **Step 2: Add inputs to the form**

In `web/templates/ticket_form.html`, locate the "Days per Week" `<label>` block (lines 40-42). Insert these blocks immediately **before** the parent_id hidden-input block (around line 44):

```html
      <label for="start_time">Start Time</label>
      <input type="datetime-local" id="start_time" name="start_time"
        value="{{if .Ticket}}{{formatDateTimeInput .Ticket.StartTime}}{{end}}">

      <label for="due_date">Due Date</label>
      <input type="datetime-local" id="due_date" name="due_date"
        value="{{if .Ticket}}{{formatDateTimeInput .Ticket.DueDate}}{{end}}">

      <label for="recurrence_count">Recurrence</label>
      <div class="recurrence-row">
        <input type="number" id="recurrence_count" name="recurrence_count" min="1"
          value="{{if .Ticket}}{{with .Ticket.RecurrenceCount}}{{.}}{{end}}{{end}}"
          placeholder="every">
        <select name="recurrence_unit">
          <option value="">—</option>
          <option value="day"{{if .Ticket}}{{if eq (deref .Ticket.RecurrenceUnit) "day"}} selected{{end}}{{end}}>day(s)</option>
          <option value="week"{{if .Ticket}}{{if eq (deref .Ticket.RecurrenceUnit) "week"}} selected{{end}}{{end}}>week(s)</option>
          <option value="month"{{if .Ticket}}{{if eq (deref .Ticket.RecurrenceUnit) "month"}} selected{{end}}{{end}}>month(s)</option>
          <option value="year"{{if .Ticket}}{{if eq (deref .Ticket.RecurrenceUnit) "year"}} selected{{end}}{{end}}>year(s)</option>
        </select>
      </div>
```

- [ ] **Step 3: Verify form renders**

Run: `cd /home/matt/codes/src/sr.ht/mr_mattr/slowmonster && go build ./...`
Expected: success.

(Manual smoke test deferred to Task 14.)

- [ ] **Step 4: Commit**

```bash
git add web/templates/ticket_form.html web/funcs.go
git -c include.path=$HOME/.config/codetyper/gitconfig commit -m "add recurrence and date fields to ticket form"
```

---

## Task 13: Web handlers parse new fields

**Files:**
- Modify: `web/handlers.go`

- [ ] **Step 1: Add a small parsing helper**

Add this helper at the bottom of `web/handlers.go`, above `getRunningTime`:

```go
// parseFormDateTime parses a value from an HTML datetime-local input into a
// *time.Time, treating empty as nil. Uses time.Local — the web layer has no
// per-user timezone today.
func parseFormDateTime(s string) *time.Time {
	if s == "" {
		return nil
	}

	t, err := time.ParseInLocation("2006-01-02T15:04", s, time.Local)
	if err != nil {
		return nil
	}

	return &t
}

// parseRecurrence reads recurrence_count and recurrence_unit from the form,
// applying the rule "empty count clears recurrence regardless of unit".
// Returns (count, unit, validationError). validationError is non-nil only
// when the user submits an unknown unit while count is set; the
// both-or-neither and needs-anchor invariants are enforced server-side.
func parseRecurrence(r *http.Request) (*int64, *string, error) {
	countStr := r.FormValue("recurrence_count")
	unitStr := r.FormValue("recurrence_unit")

	if countStr == "" {
		return nil, nil, nil
	}

	var count int64
	if _, err := fmt.Sscanf(countStr, "%d", &count); err != nil {
		return nil, nil, fmt.Errorf("invalid recurrence_count %q", countStr)
	}

	if unitStr == "" {
		return &count, nil, nil // let validateTicket surface ErrRecurrenceIncomplete
	}

	switch unitStr {
	case "day", "week", "month", "year":
		return &count, &unitStr, nil
	default:
		return nil, nil, fmt.Errorf("invalid recurrence_unit %q", unitStr)
	}
}
```

- [ ] **Step 2: Wire parsing into createTicket**

In `web/handlers.go`, replace `createTicket` (lines 149-195) with:

```go
// createTicket handles the ticket creation form submission.
func (h *handlers) createTicket(w http.ResponseWriter, r *http.Request) {
	userID := userIDFromRequest(r)

	ticket := &tickets.Ticket{
		Description: r.FormValue("description"),
		Notes:       r.FormValue("notes"),
		StartTime:   parseFormDateTime(r.FormValue("start_time")),
		DueDate:     parseFormDateTime(r.FormValue("due_date")),
	}

	if priStr := r.FormValue("priority"); priStr != "" {
		var pri int64
		if _, err := fmt.Sscanf(priStr, "%d", &pri); err == nil {
			ticket.Priority = &pri
		}
	}

	if daysStr := r.FormValue("days_in_week"); daysStr != "" {
		var days float32
		if _, err := fmt.Sscanf(daysStr, "%f", &days); err == nil {
			ticket.DaysInWeek = days
		}
	}

	count, unit, recErr := parseRecurrence(r)
	if recErr != nil {
		http.Error(w, recErr.Error(), http.StatusBadRequest)
		return
	}

	ticket.RecurrenceCount = count
	ticket.RecurrenceUnit = unit

	if parentStr := r.FormValue("parent_id"); parentStr != "" {
		pid, err := uuid.Parse(parentStr)
		if err == nil {
			ticket.ParentID = &pid
		}
	}

	_, err := tickets.CreateTicket(r.Context(), userID, ticket)
	if err != nil {
		h.serverError(w, "creating ticket", err)
		return
	}

	redirectTo := "/"
	if ticket.ParentID != nil {
		redirectTo = "/tickets/" + ticket.ParentID.String()
	}

	if isHTMX(r) {
		w.Header().Set("HX-Redirect", redirectTo)
		return
	}

	http.Redirect(w, r, redirectTo, http.StatusSeeOther)
}
```

- [ ] **Step 3: Wire parsing into updateTicket**

In `web/handlers.go`, replace `updateTicket` (lines 217-272) with:

```go
// updateTicket handles the edit ticket form submission.
func (h *handlers) updateTicket(w http.ResponseWriter, r *http.Request) {
	userID := userIDFromRequest(r)

	ticketID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		http.NotFound(w, r)
		return
	}

	ticket := &tickets.Ticket{
		ID:          ticketID,
		Description: r.FormValue("description"),
		Notes:       r.FormValue("notes"),
		StartTime:   parseFormDateTime(r.FormValue("start_time")),
		DueDate:     parseFormDateTime(r.FormValue("due_date")),
	}

	if priStr := r.FormValue("priority"); priStr != "" {
		var pri int64
		if _, err := fmt.Sscanf(priStr, "%d", &pri); err == nil {
			ticket.Priority = &pri
		}
	}

	if daysStr := r.FormValue("days_in_week"); daysStr != "" {
		var days float32
		if _, err := fmt.Sscanf(daysStr, "%f", &days); err == nil {
			ticket.DaysInWeek = days
		}
	}

	count, unit, recErr := parseRecurrence(r)
	if recErr != nil {
		http.Error(w, recErr.Error(), http.StatusBadRequest)
		return
	}

	ticket.RecurrenceCount = count
	ticket.RecurrenceUnit = unit

	if parentStr := r.FormValue("parent_id"); parentStr != "" {
		pid, err := uuid.Parse(parentStr)
		if err == nil {
			ticket.ParentID = &pid
		}
	}

	if r.FormValue("closed") == "true" {
		now := time.Now()
		ticket.ClosedAt = &now
	}

	_, err = tickets.UpdateTicket(r.Context(), userID, ticket)
	if err != nil {
		h.serverError(w, "updating ticket", err)
		return
	}

	redirectTo := "/tickets/" + ticketID.String()

	if isHTMX(r) {
		w.Header().Set("HX-Redirect", redirectTo)
		return
	}

	http.Redirect(w, r, redirectTo, http.StatusSeeOther)
}
```

- [ ] **Step 4: Build to verify**

Run: `cd /home/matt/codes/src/sr.ht/mr_mattr/slowmonster && go build ./...`
Expected: success.

- [ ] **Step 5: Run all tests**

Run: `cd /home/matt/codes/src/sr.ht/mr_mattr/slowmonster && go test -race ./...`
Expected: PASS.

- [ ] **Step 6: Commit**

```bash
git add web/handlers.go
git -c include.path=$HOME/.config/codetyper/gitconfig commit -m "parse recurrence and date fields in ticket handlers"
```

---

## Task 14: Manual verification against the dev DB

**Files:** none (manual smoke test).

This is the manual end-to-end verification stand-in for the deferred DB integration tests.

- [ ] **Step 1: Start the dev environment**

Run: `cd /home/matt/codes/src/sr.ht/mr_mattr/slowmonster && just dev`

Wait until the server logs show it's listening. The migrate step will apply migration 15 automatically.

- [ ] **Step 2: Verify schema**

In a second terminal:
```bash
podman compose --file dev/docker-compose.yml exec -T db psql -U slowmonster -d slowmonster -c '\d tickets'
```
Expected: tickets table shows the four new columns and three new constraints.

- [ ] **Step 3: Web form smoke test (recurring monthly)**

In a browser:
1. Log in to the web UI (use the existing dev credentials).
2. Click "New Ticket". Description = "rent". Set Start Time to a past date (e.g. last month, day 30). Set Recurrence = `1` `month(s)`. Save.
3. On the ticket detail, mark the ticket complete.
4. Refresh. Confirm: `start_time` advanced to the next future occurrence; `priority` is null; `completed_at` is null.
5. Verify the anchor stickiness: in `psql`, `SELECT start_time, start_time_anchor FROM tickets WHERE description='rent';` — anchor unchanged across multiple completions.

- [ ] **Step 4: YAML sync smoke test**

```bash
slowmo sync edit <some-ticket-uuid>
```
- Verify `recurrence_count` / `recurrence_unit` appear on a ticket that has them.
- Verify `start_time_anchor` / `due_date_anchor` do NOT appear in the YAML.
- Add `recurrence_count: 2` and `recurrence_unit: week` to a ticket with `start_time` set; save and re-sync.
- Confirm in `psql` that the recurrence columns and anchors were populated.

- [ ] **Step 5: Validation smoke test**

In the web form, attempt to save a ticket with `recurrence_count: 1`, `recurrence_unit: day`, and **no** start/due. Expect a 500 with the `ErrRecurrenceNeedsAnchor` message in the server log.

- [ ] **Step 6: Note any issues, then commit nothing**

This task does not produce a commit. If issues are found, file fixes against the appropriate earlier task.

---

## Self-review checklist

**Spec coverage:** Each section of the spec maps to ≥1 task:
- Data model (cols + struct + wire + YAML) → Tasks 1, 2, 9, 10, 11
- Anchor lifecycle → Task 5 (pure), Tasks 7, 8 (wired)
- Recurrence trigger → Task 6 (pure), Task 8 (wired)
- Validation → Task 4 (pure), Tasks 7, 8 (wired); YAML mirror in Task 11
- Web form → Tasks 12, 13
- gRPC layer → Task 9
- YAML sync → Task 11
- Testing → integrated into each task; manual end-to-end in Task 14

**Type/name consistency:** `applyRecurrence`, `applyAnchorLifecycle`, `validateTicket`, `advance`, `addMonthsClamped`, `addYearsClamped`, `clonePtr`, `timeEqualPtr`, `parseFormDateTime`, `parseRecurrence` — all referenced consistently across tasks.

**Placeholders:** No "TBD" / "TODO" / hand-waves. Each step shows actual code.
