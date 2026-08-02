# Remove `days_in_week` and `due_date` Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Delete the `days_in_week`, `due_date`, and `due_date_anchor` ticket fields end to end — DB, proto, domain logic, gRPC handler, web UI, MCP server, CLI, and sync YAML — per the approved spec at `docs/superpowers/specs/2026-08-02-remove-due-date-days-in-week-design.md`.

**Architecture:** Work top-down so every task compiles and tests green on its own: first the migration (task 1), then the behavior that *uses* the fields (sorting, validation, recurrence — tasks 2–4), then each surface (web, CLI, sync, MCP — tasks 5–8), then the proto + generated code + all `api.Ticket` consumers in one task (9), then the internal `Ticket` struct + SQL (10), and a final sweep (11). Struct fields stay in place, unused, until every reader is gone.

**Tech Stack:** Go 1.26, pgx named args, protobuf (`just generate`), html/template, yaml.v3.

**Working directory:** the `trees/remove-due-date` worktree. All commands run from its root. `just test [path]` = `go test -race`; `just lint` = golangci-lint + nilaway.

**Lint gates (from prior sessions):** golangci-lint enforces `wsl` (blank lines after blocks / before returns), `paralleltest` (`t.Parallel()` in new tests), `testpackage` (tests in `_test` package unless the file is `*_internal_test.go`). Match the style of the file you're editing. If `protoc` is missing for `just generate`, provision it without root: `apk fetch` + extract per the memory note (protoc + protoc-gen-go/-go-grpc via `go install`).

**Behavior changes (from the spec — the "why" behind tasks 2–4):**
1. Recurrence anchors on `start_time` only; `ErrRecurrenceNeedsAnchor` message becomes "a recurring ticket requires start_time".
2. Sorting: "due within 7 days → priority group 1" rule is gone; group 1 is explicit priority 1 only.
3. `ErrDueBeforeStart`, `ErrDueDateBeforeStart`, `ErrDaysInWeekRange` are deleted. All three sentinels are package-local (verified — no cross-package references).

---

### Task 1: Migration 30 + seed data

**Files:**
- Create: `internal/migrations/30_remove_days_in_week_due_date.up.sql`
- Create: `internal/migrations/30_remove_days_in_week_due_date.down.sql`
- Modify: `dev/seed.sql:15-45`

- [ ] **Step 1: Write the up migration**

`internal/migrations/30_remove_days_in_week_due_date.up.sql`:

```sql
-- Preserve recurrence cadence for tickets anchored only on a due date by
-- promoting the due date to the start time before dropping the columns.
UPDATE tickets
SET start_time = due_date,
    start_time_anchor = due_date_anchor
WHERE recurrence_count IS NOT NULL
  AND start_time IS NULL
  AND due_date IS NOT NULL;

ALTER TABLE tickets
    DROP COLUMN days_in_week,
    DROP COLUMN due_date,
    DROP COLUMN due_date_anchor;
```

- [ ] **Step 2: Write the down migration**

`internal/migrations/30_remove_days_in_week_due_date.down.sql`:

```sql
-- Columns are restored with their original shapes (migrations 2/8/15:
-- nullable, no defaults). Dropped data is not recoverable.
ALTER TABLE tickets
    ADD COLUMN days_in_week DECIMAL(10, 2),
    ADD COLUMN due_date TIMESTAMPTZ,
    ADD COLUMN due_date_anchor TIMESTAMPTZ;
```

- [ ] **Step 3: Update `dev/seed.sql`**

Remove the `days_in_week` column and its values from all four ticket INSERTs. The column lists become `(id, user_id, description, priority)` / `(id, user_id, description, priority, parent_id)`, and each VALUES row drops its first numeric literal. Example — the top-level block becomes:

```sql
-- Top-level tickets
INSERT INTO tickets (id, user_id, description, priority) VALUES
    (gen_random_uuid(), (SELECT id FROM users WHERE username = 'dev'), 'Project Alpha', 1),
    (gen_random_uuid(), (SELECT id FROM users WHERE username = 'dev'), 'Bug fixes', 2),
    (gen_random_uuid(), (SELECT id FROM users WHERE username = 'dev'), 'Documentation', 3);
```

Apply the same transformation to the three child-ticket INSERT blocks (`days_in_week` is the value right before `priority` in each row: `5,1` → `1`, `3,2` → `2`, etc.).

- [ ] **Step 4: Verify**

Run: `go build ./...` (the `//go:embed *.sql` glob picks the files up; nothing else compiles against them). Expected: clean build. `grep -c days_in_week dev/seed.sql` → `0`.

- [ ] **Step 5: Commit**

```bash
git add internal/migrations/30_remove_days_in_week_due_date.up.sql internal/migrations/30_remove_days_in_week_due_date.down.sql dev/seed.sql
git commit -m "feat: add migration 30 dropping days_in_week and due date columns"
```

---

### Task 2: Drop the due-soon sort rule (`internal/tickets/sort.go` + web callers)

`EffectivePriority` is exported and called from `web/handlers_priorities.go` with a `oneWeek` argument; the signature shrinks to `(t *Ticket, now time.Time)`, so the web call sites change in this task too (behavior + signature must land together to compile).

**Files:**
- Modify: `internal/tickets/sort.go`
- Modify: `internal/tickets/sort_test.go:36-44`
- Modify: `web/handlers_priorities.go:149-154,166-171,203-208`
- Modify: `web/handlers_priorities_internal_test.go:26,94-99`

- [ ] **Step 1: Update the sort tests to the new behavior**

In `internal/tickets/sort_test.go`, the table cases at lines 36–44: **delete both cases** (`"due within a week becomes P1"` and `"due far future is not P1 alone"`) outright — do not retarget them, since the `DueDate` field itself is removed in Task 10 — plus the `soon` / `farFuture` helper vars if nothing else uses them. Update every call of `tickets.EffectivePriority(...)` in the file to the two-argument form `EffectivePriority(&tc.ticket, now)`.

In `web/handlers_priorities_internal_test.go`:
- Line 26: delete the row `{ID: uuid.New(), DueDate: &soon}, // implicit P1` and adjust the test's expected group counts accordingly.
- Lines 94–99: delete `farDue := ...` and the `{ID: uuid.New(), DueDate: &soon}, // implicit P1, excluded` row; a far-future due date no longer implies anything, so if `farDue` was asserted as *unprioritized*, replace it with a plain `tickets.Ticket{ID: uuid.New()}` row to keep that assertion. Remove `soon`/`farFuture` vars if now unused.

- [ ] **Step 2: Run tests to verify they fail**

Run: `just test ./internal/tickets/... ./web/...`
Expected: FAIL — compile error (`EffectivePriority` still takes three args).

- [ ] **Step 3: Implement**

`internal/tickets/sort.go` — full new content of the changed parts:

```go
// SortForDisplay sorts tickets using the same grouping strategy as the CLI
// reorder session: effective priority (considering explicit priority and
// start times), then by order within each group, then by ID.
func SortForDisplay(tix []Ticket, now time.Time) {
	sort.SliceStable(tix, func(i, j int) bool {
		pi, hi := EffectivePriority(&tix[i], now)
		pj, hj := EffectivePriority(&tix[j], now)
		// ... rest of the comparator is unchanged ...
```

```go
// EffectivePriority computes the display priority for an internal ticket,
// mirroring the groupTickets logic from the CLI reorder session:
//   - Priority 1: explicit priority=1
//   - Priority 2: explicit priority=2 or start_time <= now
//   - Priority N (N>=3): explicit priority=N
//   - Unprioritized: everything else (hasPriority=false)
func EffectivePriority(t *Ticket, now time.Time) (int64, bool) {
	switch {
	case t.Priority != nil && *t.Priority == priorityOne:
		return priorityOne, true
	case isPriorityTwo(t, now):
		return priorityTwo, true
	case t.Priority != nil && *t.Priority >= explicitPriorityFloor:
		return *t.Priority, true
	default:
		return 0, false
	}
}
```

Delete `isPriorityOne` entirely and the `oneWeek := now.Add(7 * 24 * time.Hour)` line in `SortForDisplay`. Keep `isPriorityTwo` as-is.

In `web/handlers_priorities.go`, at each of the three call sites (lines ~149–154, ~166–171, ~203–208): delete the `oneWeek := now.Add(7 * 24 * time.Hour)` line and drop the third argument from the `tickets.EffectivePriority(...)` call.

- [ ] **Step 4: Run tests to verify they pass**

Run: `just test ./internal/tickets/... ./web/...`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/tickets/sort.go internal/tickets/sort_test.go web/handlers_priorities.go web/handlers_priorities_internal_test.go
git commit -m "feat: drop due-soon rule from effective priority"
```

---

### Task 3: Validation — recurrence requires `start_time`

**Files:**
- Modify: `internal/tickets/validate.go`
- Modify: `internal/tickets/validate_test.go`

- [ ] **Step 1: Update the validation tests**

In `internal/tickets/validate_test.go`, delete these table cases (by name):
- `"recurrence with due_date only is fine"` (lines ~99–107)
- `"recurrence with year unit and due_date is fine"` (~132–142)
- `"due_date before start_time fails"` (~143–151)
- `"due_date equal to start_time fails (must be strictly after)"` (~152–158)
- `"recurrence + due_date without due_date_anchor fails"` (~172–181)

The existing `wantErr: tickets.ErrRecurrenceNeedsAnchor` case at line ~85 (recurrence with no times at all) stays and still passes — the error's message changes but the sentinel identity is the same.

- [ ] **Step 2: Run tests to verify they fail**

Run: `just test -run TestValidate ./internal/tickets/...`
Expected: FAIL — the `"recurrence with due_date only ..."` deletions leave behavior untested but the remaining suite still passes; the actual failure appears at Step 3's compile stage if any deleted-case helper is now unused. If everything passes at this step, that is acceptable — proceed (removal-style TDD: the code change in Step 3 is what the remaining tests must survive).

- [ ] **Step 3: Implement**

`internal/tickets/validate.go` — new sentinel block and functions:

```go
// Validation sentinel errors. Each is mapped at the surface (gRPC, web,
// sync) to a user-facing message.
var (
	ErrRecurrenceIncomplete  = errors.New("recurrence_count and recurrence_unit must be set together")
	ErrRecurrenceNonPositive = errors.New("recurrence_count must be at least 1")
	ErrRecurrenceUnitInvalid = errors.New("recurrence_unit must be one of: day, week, month, year")
	ErrRecurrenceNeedsAnchor = errors.New("a recurring ticket requires start_time")
	ErrAnchorMissing         = errors.New("recurrence anchor not set; this is a server-side bug")
)
```

```go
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
		return validateRecurrence(t)
	}

	return nil
}

// validateRecurrence checks the recurrence-specific invariants. It must only
// be called when RecurrenceCount and RecurrenceUnit are both set.
func validateRecurrence(t *Ticket) error {
	if *t.RecurrenceCount < 1 {
		return ErrRecurrenceNonPositive
	}

	if !isValidRecurrenceUnit(*t.RecurrenceUnit) {
		return ErrRecurrenceUnitInvalid
	}

	if t.StartTime == nil {
		return ErrRecurrenceNeedsAnchor
	}

	if t.StartTimeAnchor == nil {
		return ErrAnchorMissing
	}

	return nil
}
```

(`ErrDueBeforeStart` is deleted; the due-before-start check in `validateTicket` is gone.)

- [ ] **Step 4: Run tests to verify they pass**

Run: `just test ./internal/tickets/...`
Expected: PASS. Note: `recurrence_test.go` cases that set `DueDate`-only recurrence may now fail validation — those are removed in Task 4; if this task's test run trips over them, delete the failing due-only *validate-path* cases here and leave the lifecycle/apply cases for Task 4.

- [ ] **Step 5: Commit**

```bash
git add internal/tickets/validate.go internal/tickets/validate_test.go
git commit -m "feat: recurrence validation requires start_time"
```

---

### Task 4: Recurrence — drop the due-date anchor machinery

**Files:**
- Modify: `internal/tickets/recurrence.go:90-200`
- Modify: `internal/tickets/recurrence_test.go`

- [ ] **Step 1: Update the recurrence tests**

In `internal/tickets/recurrence_test.go`:
- Delete the subtest starting at line ~273 that exercises a start+due pair (creates `dueAnchor`, asserts `DueDate`/gap — lines ~273–305).
- Delete the subtest `"due-only ticket advances due, leaves start nil"` (~307–330).
- In the anchor-lifecycle table: delete cases `"recurrence newly added with due_date snapshots anchor"` (~362–366), the case(s) at ~405–420 that carry `DueDate`/`DueDateAnchor` fixtures, and `"due_date cleared under active recurrence clears its anchor only"` (~423–430). Remove the `wantDueAnchor` field from the table struct and its assertion (`tickets.TimeEqualPtr(merged.DueDateAnchor, tc.wantDueAnchor)` at ~479–481). Strip `DueDate:`/`DueDateAnchor:` lines from any remaining fixtures.

- [ ] **Step 2: Run tests to verify current state**

Run: `just test -run TestApply ./internal/tickets/...`
Expected: PASS (deletions only). The code change lands next; remaining tests must stay green after it.

- [ ] **Step 3: Implement**

`internal/tickets/recurrence.go` — replace `applyAnchorLifecycle` and `applyRecurrence`:

```go
// applyAnchorLifecycle maintains the start_time_anchor field on `merged`
// according to the rules in the spec. Must be called after merging user
// input but before validateTicket and any recurrence shift. `old` is the
// ticket as loaded from the DB. `merged` is what the user is asking us to
// write.
func applyAnchorLifecycle(old, merged *Ticket) {
	mergedHasRecurrence := merged.RecurrenceCount != nil
	oldHadRecurrence := old.RecurrenceCount != nil

	if !mergedHasRecurrence {
		merged.StartTimeAnchor = nil

		return
	}

	if !oldHadRecurrence {
		merged.StartTimeAnchor = clonePtr(merged.StartTime)

		return
	}

	// Recurrence active in both old and merged. Re-anchor on retarget; else
	// preserve the existing anchor.
	switch {
	case merged.StartTime == nil:
		merged.StartTimeAnchor = nil
	case !timeEqualPtr(old.StartTime, merged.StartTime):
		merged.StartTimeAnchor = clonePtr(merged.StartTime)
	default:
		merged.StartTimeAnchor = clonePtr(old.StartTimeAnchor)
	}
}
```

```go
// applyRecurrence shifts start_time forward to the next future occurrence
// relative to `now`, then clears completed_at, priority, and order. The
// anchor is not touched. Caller must have already verified the trigger
// fires (old.CompletedAt nil, merged.CompletedAt non-nil, recurrence set).
func applyRecurrence(t *Ticket, now time.Time) {
	if t.RecurrenceCount == nil || t.RecurrenceUnit == nil {
		return
	}

	if t.StartTimeAnchor != nil {
		count := *t.RecurrenceCount
		unit := *t.RecurrenceUnit

		for n := int64(1); ; n++ {
			next := advance(*t.StartTimeAnchor, n, count, unit)
			if next.After(now) {
				t.StartTime = &next

				break
			}
		}
	}

	t.CompletedAt = nil
	t.Priority = nil
	t.Order = nil
}
```

(`advance`, the clamped-month/year helpers, `clonePtr`, and `timeEqualPtr` are untouched.)

- [ ] **Step 4: Run tests to verify they pass**

Run: `just test ./internal/tickets/...`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/tickets/recurrence.go internal/tickets/recurrence_test.go
git commit -m "feat: recurrence shifts start_time only"
```

---

### Task 5: Web — form, templates, within-bucket sort

**Files:**
- Modify: `web/handlers.go:301-316`
- Modify: `web/handlers_priorities.go:228-246`
- Modify: `web/templates/ticket_form.html:41-60`
- Modify: `web/templates/priority_page.html:17`
- Modify: `web/templates/ticket_detail_partial.html:56-57`
- Modify: `web/templates/ticket_list.html:11`
- Modify: `web/templates/unprioritized_page.html:16`
- Modify: `web/handlers_priorities_internal_test.go:140-142`
- Modify: `web/ticket_form_internal_test.go:16,28,33`

- [ ] **Step 1: Update the web tests**

- `web/handlers_priorities_internal_test.go` (~140–142): the `sortPriorityRows` fixture currently orders by due date. Rewrite the rows to exercise start_time ordering instead, e.g.:

```go
	rows := []priorityRow{
		{Ticket: tickets.Ticket{ID: id(3), StartTime: timeAt(20)}},
		{Ticket: tickets.Ticket{ID: id(1)}}, // no start time — sorts last
		{Ticket: tickets.Ticket{ID: id(2), StartTime: timeAt(10)}},
	}
```

and update the expected order assertion to `id(2), id(3), id(1)` (start_time asc, nil last). Match the surrounding table/assertion style.

- `web/ticket_form_internal_test.go`: the test asserts hidden clear-tracking for `start_time` and `due_date` (loop at line 33). Remove `"due_date"` from the loop slice, remove `DueDate: &now` from the fixture at line 28, and reword the comment at line 16 to mention only start times.

- [ ] **Step 2: Run tests to verify they fail**

Run: `just test ./web/...`
Expected: FAIL — `sortPriorityRows` still sorts by due date, so the new expected order is wrong.

- [ ] **Step 3: Implement**

- `web/handlers.go`: delete line 302 (`ticket.DueDate = parseFormDateTime(r.FormValue("due_date"), loc)`) and the `days_in_week` block (lines 311–316).
- `web/handlers_priorities.go` — replace `sortPriorityRows`:

```go
// sortPriorityRows orders rows for display within one priority bucket:
// start_time asc (nil last), then id asc. `order` is intentionally ignored —
// it is per-parent and not comparable across the tree.
func sortPriorityRows(rows []priorityRow) {
	sort.SliceStable(rows, func(i, j int) bool {
		ti, tj := rows[i].Ticket, rows[j].Ticket

		if v := compareNilLast(ti.StartTime, tj.StartTime); v != 0 {
			return v < 0
		}

		return ti.ID.String() < tj.ID.String()
	})
}
```

- Templates — delete these lines verbatim:
  - `priority_page.html:17`, `ticket_list.html:11`, `unprioritized_page.html:16`, `ticket_detail_partial.html:56`: the `{{if .Ticket.DueDate}}<span class="badge due">Due {{formatDate .Ticket.DueDate}}</span>{{end}}` line.
  - `ticket_detail_partial.html:57`: the `{{if gt .Ticket.DaysInWeek 0.0}}...days/week...{{end}}` badge line.
  - `ticket_form.html`: the whole "Days per Week" form group (label + number input, lines ~41–45) and the whole "Due Date" form group (label + datetime-local input + Clear button, lines ~53–60). Leave the Start Time group intact.

- [ ] **Step 4: Run tests to verify they pass**

Run: `just test ./web/...`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add web/handlers.go web/handlers_priorities.go web/templates/ web/handlers_priorities_internal_test.go web/ticket_form_internal_test.go
git commit -m "feat: remove due date and days-per-week from web UI"
```

---

### Task 6: CLI sort + reorder groups (`slowmo/tickets`)

**Files:**
- Modify: `slowmo/tickets/sort.go`
- Modify: `slowmo/tickets/reorder.go:105-146`
- Modify: `slowmo/tickets/sort_test.go`
- Modify: `slowmo/tickets/reorder_test.go`

- [ ] **Step 1: Update the CLI tests**

- `slowmo/tickets/sort_test.go`: delete the fixture rows `{Id: "ggg", Description: "Due far", DueDate: &twoWeeks}` and `{Id: "bbb", Description: "Due soon", DueDate: &threeDays}` (adjusting the expected-order assertions and the group comment at line ~36), and delete the whole `TestSortForDisplayDueDateOverridesPriority` function (lines ~70–86). Remove now-unused `twoWeeks`/`threeDays` vars.
- `slowmo/tickets/reorder_test.go`: delete the fixtures/cases that place a ticket in group 1 via `DueDate` (8 references — grep `DueDate` in the file) and fix the expected group memberships.

- [ ] **Step 2: Run tests to verify they fail**

Run: `just test ./slowmo/tickets/...`
Expected: FAIL if any reordered expectations now disagree with the still-present due-soon logic; PASS is also acceptable if the deletions were self-contained — proceed either way.

- [ ] **Step 3: Implement**

`slowmo/tickets/sort.go`:
- In `SortForDisplay`, delete the `oneWeek := now.Add(7 * 24 * time.Hour)` line and pass `(tix[i], now)` / `(tix[j], now)` to `apiEffectivePriority`.
- Replace `apiEffectivePriority` and delete `dueWithin`:

```go
func apiEffectivePriority(t *api.Ticket, now time.Time) (int64, bool) {
	switch {
	case hasPriorityValue(t, priorityOne):
		return priorityOne, true
	case hasPriorityValue(t, priorityTwo) || startedBy(t, now):
		return priorityTwo, true
	case t.Priority != nil && t.GetPriority() >= priorityThree:
		return t.GetPriority(), true
	default:
		return 0, false
	}
}
```

- Update the package/function comments that mention due dates (line ~11).

`slowmo/tickets/reorder.go`:
- Delete the `oneWeek := now.Add(7 * 24 * time.Hour)` line (~108) and change the call to `assignGroup1(tickets, assigned)`.
- In `assignGroup1`: change the signature to `func assignGroup1(tickets []*api.Ticket, assigned map[string]bool) []*api.Ticket`, update its doc comment to "collects tickets with explicit priority 1", and delete the entire second `for` loop (lines ~133–145) that promotes due-soon tickets.
- If `now` (or the `time` import) becomes unused in the enclosing function, remove it.

- [ ] **Step 4: Run tests to verify they pass**

Run: `just test ./slowmo/tickets/...`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add slowmo/tickets/sort.go slowmo/tickets/reorder.go slowmo/tickets/sort_test.go slowmo/tickets/reorder_test.go
git commit -m "feat: drop due-soon grouping from CLI sort and reorder"
```

---

### Task 7: Sync YAML (`slowmo/sync/marshal.go`)

**Files:**
- Modify: `slowmo/sync/marshal.go`
- Modify: `slowmo/sync/marshal_test.go`

- [ ] **Step 1: Update the marshal tests**

In `slowmo/sync/marshal_test.go`:
- Remove `DueDate: "now"` from the fixture (~line 22) and the `{"DueDate", ft.DueDate}` entry from the NOW-resolution table (~line 43).
- Remove the `due_date: ""` line (and any `days_in_week:` line) from golden YAML literals (~line 75).
- In the "anchors never appear in YAML" loop (~line 136), drop `"due_date_anchor"` from the key list, keeping `"start_time_anchor"`.
- Delete any validation test cases for `ErrDaysInWeekRange` / `ErrDueDateBeforeStart` and any due-based `ErrRecurrenceNeedsAnchor` cases (a recurrence case with only `due_date` set should now be deleted, not retargeted, since the field is gone).

- [ ] **Step 2: Run tests to verify they fail**

Run: `just test ./slowmo/sync/...`
Expected: FAIL — golden YAML no longer matches the marshaler's output (it still emits `due_date` / `days_in_week`).

- [ ] **Step 3: Implement**

In `slowmo/sync/marshal.go`:
- Sentinels: delete `ErrDaysInWeekRange` and `ErrDueDateBeforeStart`; change `ErrRecurrenceNeedsAnchor` to `errors.New("a recurring ticket requires start_time")`.
- `FileTicket`: delete the `DueDate` and `DaysInWeek` fields (lines 60–61). The comment about declaration order stands — the remaining order is the new on-disk layout.
- `resolveNowFields`: delete `resolve(&ft.DueDate)`.
- `FileTicketToAPI`: delete `DaysInWeek: float64(ft.DaysInWeek),` from the struct literal and the `setOptionalNanos(ft.DueDate, &t.DueDate)` line.
- `apiToFileTicket`: delete `DaysInWeek: internal.DaysInWeek,` and `DueDate: tickets.OptionalTimeStr(internal.DueDate, loc),`.
- `validateFileTicket`: delete the `ft.DaysInWeek < 0 || ft.DaysInWeek > 7` check.
- `validateFileTicketTimes` — replace with:

```go
func validateFileTicketTimes(ft *FileTicket, loc *time.Location) error {
	timeFields := []struct {
		value string
		name  string
	}{
		{ft.StartTime, "start_time"},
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

	return nil
}
```

- `validateFileRecurrence`: the anchor check becomes:

```go
	if ft.StartTime == "" {
		return ErrRecurrenceNeedsAnchor
	}
```

- [ ] **Step 4: Run tests to verify they pass**

Run: `just test ./slowmo/sync/...`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add slowmo/sync/marshal.go slowmo/sync/marshal_test.go
git commit -m "feat: remove due_date and days_in_week from sync YAML"
```

---

### Task 8: MCP server (`internal/mcpserver/tickets.go`)

No mcpserver tests reference these fields (verified by grep), so this is a straight removal; the package's existing tests are the guard.

**Files:**
- Modify: `internal/mcpserver/tickets.go`

- [ ] **Step 1: Remove the fields and their plumbing**

- `TicketDTO`: delete the `DueDate`, `DueDateAnchor`, and `DaysInWeek` fields; in `ticketToDTO`, delete the `DaysInWeek:`, `DueDate:`, and `DueDateAnchor:` assignment lines.
- `TicketListItem`: delete `DueDate` and `DaysInWeek`; in `ticketToListItem`, delete the `DaysInWeek:` and `DueDate:` lines.
- `formatTicketDetail`: delete the `if d.DueDate != "" { ... }` block (lines ~159–161).
- `CreateTicketInput`: delete `DueDate`, `DueDateAnchor`, `DaysInWeek`.
- `buildTicketForCreate`: delete `DaysInWeek: in.DaysInWeek,` and the two loop entries `{s: in.DueDate, out: &t.DueDate}` and `{s: in.DueDateAnchor, out: &t.DueDateAnchor}`.
- `UpdateTicketInput`: delete `DaysInWeek` and `DueDate`.
- `mergeTicketUpdate`: delete the `if in.DaysInWeek != nil { ... }` block.
- `applyTicketTimeUpdates`: delete the `{in.DueDate, &existing.DueDate}` loop entry and reword the function comment to mention only `start_time`.

- [ ] **Step 2: Verify**

Run: `just test ./internal/mcpserver/...` and `go build ./...`
Expected: PASS / clean build (api.Ticket still carries the fields until Task 9; the MCP layer simply no longer touches them).

- [ ] **Step 3: Commit**

```bash
git add internal/mcpserver/tickets.go
git commit -m "feat: remove due_date and days_in_week from MCP tools"
```

---

### Task 9: Proto removal + regenerate + all `api.Ticket` consumers

Removing the proto fields breaks every remaining `GetDaysInWeek`/`DueDate` accessor at once, so proto edit, regeneration, and consumer fixes land in one task.

**Files:**
- Modify: `api/ticket.proto`
- Regenerate: `api/ticket.pb.go` (via `just generate` — never by hand)
- Modify: `api/ticket_handler.go:142,151,153,164,193-196,203-206`
- Modify: `api/ticket_handler_test.go` (~51 references)
- Modify: `slowmo/tickets/ticket.go` (struct + `AToTicket`)
- Modify: `slowmo/tickets/notes.go:36,40`
- Modify: `slowmo/tickets/child_order.go:336,341`

- [ ] **Step 1: Edit the proto**

`api/ticket.proto` — the `Ticket` message becomes:

```proto
message Ticket {
  reserved 4, 8, 17;
  reserved "days_in_week", "due_date", "due_date_anchor";

  string id = 1;
  string description = 2;
  optional int64 closed_at = 3;
  optional int64 priority = 5;
  optional string parent_id = 6;
  optional int64 start_time = 7;
  string notes = 9;
  int64 created_at = 10;
  int64 updated_at = 11;
  optional double order = 12;
  optional int64 completed_at = 13;
  optional int64 recurrence_count = 14;
  optional string recurrence_unit = 15;
  optional int64 start_time_anchor = 16;
}
```

- [ ] **Step 2: Regenerate**

Run: `just generate`
Expected: `api/ticket.pb.go` regenerated without the three fields. (If `protoc` is unavailable, provision per the header note.)

- [ ] **Step 3: Fix the consumers**

`go build ./...` now lists every breakage. Fix each by deletion:
- `api/ticket_handler.go`: in `aToTicket` delete `DaysInWeek: float32(a.GetDaysInWeek()),`, `DueDate: nanoToTimePtr(a.DueDate),`, `DueDateAnchor: nanoToTimePtr(a.DueDateAnchor),`; in `ticketToA` delete `DaysInWeek: float64(t.DaysInWeek),` and the two `if t.DueDate != nil { ... }` / `if t.DueDateAnchor != nil { ... }` blocks.
- `slowmo/tickets/ticket.go`: delete the `DueDate`, `DueDateAnchor`, `DaysInWeek` fields from the `Ticket` struct; in `AToTicket` delete `DaysInWeek: float32(a.GetDaysInWeek()),` and the `if a.DueDate != nil { ... }` / `if a.DueDateAnchor != nil { ... }` blocks.
- `slowmo/tickets/notes.go`: delete `DaysInWeek: ticket.GetDaysInWeek(),` and `DueDate: ticket.DueDate,` from the update literal.
- `slowmo/tickets/child_order.go`: delete `DaysInWeek: src.GetDaysInWeek(),` and `DueDate: src.DueDate,` from `cloneTicketWithOrder`.
- `api/ticket_handler_test.go`: delete every fixture assignment and assertion for `DaysInWeek` / `DueDate` / `DueDateAnchor` (grep the file; ~51 lines). Where an assertion compared round-tripping of these fields, delete the assertion, not the whole test.
- Any other file `go build ./...` flags: same treatment (delete the reference).

- [ ] **Step 4: Verify**

Run: `just test ./api/... ./slowmo/...` then `go build ./...`
Expected: PASS / clean.

- [ ] **Step 5: Commit**

```bash
git add api/ticket.proto api/ticket.pb.go api/ticket_handler.go api/ticket_handler_test.go slowmo/tickets/
git commit -m "feat: remove days_in_week and due date fields from ticket proto"
```

---

### Task 10: Internal `Ticket` struct + SQL

**Files:**
- Modify: `internal/tickets/ticket.go:34,37-56,171,215-234,255-256,280,289-306,377-392,465,470`

- [ ] **Step 1: Strip the struct and queries**

In `internal/tickets/ticket.go`:
- `ticketColumns` (line 34) becomes:

```go
const ticketColumns = `id, user_id, description, notes, closed_at, completed_at, priority, "order", parent_id, start_time, recurrence_count, recurrence_unit, start_time_anchor, created_at, updated_at`
```

- `Ticket` struct: delete the `DueDateAnchor`, `DueDate`, and `DaysInWeek` fields.
- The recursive-CTE query (line ~171) and the two parent-projection column lists (~215–216, ~225–226) and the final SELECT list (~233–234): remove `days_in_week`, `due_date`, `due_date_anchor` (with their `t.`/`p.` prefixes) from each list.
- The row `Scan` (~255–256): remove `&t.DaysInWeek`, `&t.DueDate`, `&t.DueDateAnchor` — keep the remaining order aligned with the column list.
- Comment at ~280 mentioning `start_time / due_date`: reword to `start_time`.
- INSERT (~289): remove `days_in_week`, `due_date`, `due_date_anchor` from both the column list and the `@`-placeholder list, and delete the `"days_in_week": ticket.DaysInWeek,`, `"due_date": ticket.DueDate,`, `"due_date_anchor": ticket.DueDateAnchor,` named args.
- UPDATE (~377): same removal from the SET clause and named args (~383, ~388, ~392).
- `mergeTicket`: delete `old.DaysInWeek = updated.DaysInWeek` (~465) and `old.DueDate = updated.DueDate` (~470).

- [ ] **Step 2: Verify**

Run: `go build ./...` then `just test`
Expected: clean build, full unit suite PASS. If any test still constructs a `Ticket{DueDate: ...}` the build output names it — delete the reference (earlier tasks should have caught them all).

- [ ] **Step 3: Commit**

```bash
git add internal/tickets/ticket.go
git commit -m "feat: drop days_in_week and due date columns from ticket queries"
```

---

### Task 11: Final sweep — grep, docs, full gates

**Files:**
- Modify: `CLAUDE.md` (worktree root — sync-section field lists)

- [ ] **Step 1: Residual-reference grep**

Run:

```bash
grep -rn "DueDate\|DaysInWeek\|due_date\|days_in_week" --include='*.go' --include='*.html' --include='*.proto' --include='*.sql' . | grep -v '/docs/' | grep -v '_migrations/8_\|_migrations/11_\|_migrations/15_\|migrations/30_'
```

(BusyBox grep on the host lacks `--include`; inside the dev container GNU grep has it — otherwise pipe `grep -rn ... .` through `grep -v '\.git/'` and the same filters.)

Expected: zero hits. Any hit is an escaped reference — fix it before proceeding.

- [ ] **Step 2: Update `CLAUDE.md`**

In the worktree's `CLAUDE.md` sync section, the FileTicket field list mentions `days_in_week` and `start_time`/`due_date`. Remove `days_in_week` and `due_date` from those lists (the sentence becomes `start_time`/`closed_at`/`completed_at`).

- [ ] **Step 3: Format, lint, full tests**

Run, in order:

```bash
just format
just lint
just test
```

Expected: no diffs from format (or commit them), lint clean (golangci-lint + nilaway), full suite PASS.

- [ ] **Step 4: Optional integration verification**

If a dev Postgres is available: `just dev` (applies migration 30), `just seed`, then `just test-integration`. Otherwise note in the final report that integration tests were not run.

- [ ] **Step 5: Commit**

```bash
git add CLAUDE.md
git commit -m "docs: drop days_in_week and due_date from CLAUDE.md field lists"
```
