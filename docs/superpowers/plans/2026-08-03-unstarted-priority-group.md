# Unstarted Priority Group Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Tickets with a future `start_time` display in a new "Unstarted" group; started tickets display under their explicit priority (the old "past start_time ⇒ priority 2" promotion is removed), and recurrence stops clearing priority/order.

**Architecture:** A display-group classifier per layer (`Group` in `internal/tickets`, `apiGroup` in `slowmo/tickets`) replaces the effective-priority functions. Group order everywhere: Priority 1..N, Unprioritized, Unstarted. Grouping is pure display classification — it never writes `priority`/`order`. Spec: `docs/superpowers/specs/2026-08-03-unstarted-priority-group-design.md`.

**Tech Stack:** Go, `html/template` web frontend, Cobra CLI. Test with `just test`, lint with `just lint`, format with `just format`. All work in the worktree `/home/matt/repos/slowmonster/trees/unstarted-priority-group` (branch `unstarted-priority-group`).

**Design note (refines one spec sentence):** on the reorder page, lines left under `# Unstarted` are **untouched** (no priority assignment AND no clear). They cannot inherit the unprioritized section's "clear" semantics: unstarted tickets can carry an explicit priority, and pushing an *unedited* page must be a no-op. Deleting a line entirely still clears (existing removal semantics). Moving a line from `# Unstarted` into `# Priority N` assigns priority N as usual.

**Repo conventions that will bite you if ignored:**
- Tests: external test package (`package tickets_test` etc.), `t.Parallel()` in every test and subtest (paralleltest lint), blank lines per `wsl` style (match surrounding code).
- Run a scoped lint before each commit: `just lint` (golangci-lint + nilaway).
- Every function takes `ctx` first if it does I/O — none of the functions in this plan do; classifiers/sorters take `(t, now)`.

---

### Task 1: Add `Group` classifier to `internal/tickets`

The classifier is added alongside the existing `EffectivePriority` (deleted in Task 4) so the build stays green throughout.

**Files:**
- Modify: `internal/tickets/sort.go`
- Test: `internal/tickets/sort_test.go`

- [ ] **Step 1: Write the failing test**

Append to `internal/tickets/sort_test.go`:

```go
func TestGroup(t *testing.T) { //nolint:funlen // exhaustive table-driven test
	t.Parallel()

	now := time.Date(2026, 8, 3, 12, 0, 0, 0, time.UTC)

	past := now.Add(-1 * time.Hour)
	future := now.Add(1 * time.Hour)

	int64p := func(n int64) *int64 { return &n }

	cases := []struct {
		name   string
		ticket tickets.Ticket
		want   tickets.DisplayGroup
	}{
		{
			name:   "future start_time is unstarted",
			ticket: tickets.Ticket{StartTime: &future},
			want:   tickets.DisplayGroup{Kind: tickets.GroupUnstarted},
		},
		{
			name:   "future start_time with explicit priority is still unstarted",
			ticket: tickets.Ticket{StartTime: &future, Priority: int64p(3)},
			want:   tickets.DisplayGroup{Kind: tickets.GroupUnstarted},
		},
		{
			name:   "past start_time without priority is unprioritized",
			ticket: tickets.Ticket{StartTime: &past},
			want:   tickets.DisplayGroup{Kind: tickets.GroupUnprioritized},
		},
		{
			name:   "start_time equal to now counts as started",
			ticket: tickets.Ticket{StartTime: &now, Priority: int64p(2)},
			want:   tickets.DisplayGroup{Kind: tickets.GroupNumbered, Level: 2},
		},
		{
			name:   "past start_time with priority uses the priority",
			ticket: tickets.Ticket{StartTime: &past, Priority: int64p(5)},
			want:   tickets.DisplayGroup{Kind: tickets.GroupNumbered, Level: 5},
		},
		{
			name:   "explicit P1",
			ticket: tickets.Ticket{Priority: int64p(1)},
			want:   tickets.DisplayGroup{Kind: tickets.GroupNumbered, Level: 1},
		},
		{
			name:   "no signals is unprioritized",
			ticket: tickets.Ticket{},
			want:   tickets.DisplayGroup{Kind: tickets.GroupUnprioritized},
		},
		{
			name:   "non-positive priority is unprioritized",
			ticket: tickets.Ticket{Priority: int64p(0)},
			want:   tickets.DisplayGroup{Kind: tickets.GroupUnprioritized},
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()

			got := tickets.Group(&c.ticket, now)

			if got != c.want {
				t.Errorf("Group = %+v, want %+v", got, c.want)
			}
		})
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `just test -run TestGroup ./internal/tickets/...`
Expected: FAIL — `undefined: tickets.Group`, `undefined: tickets.DisplayGroup`

- [ ] **Step 3: Write the implementation**

Add to `internal/tickets/sort.go` (leave `EffectivePriority`, `isPriorityTwo`, and the priority constants in place for now — Task 4 removes them):

```go
// GroupKind identifies which display group a ticket belongs to. Declaration
// order is display order: numbered priorities, then unprioritized, then
// unstarted.
type GroupKind int

// Display group kinds, in display order.
const (
	GroupNumbered GroupKind = iota
	GroupUnprioritized
	GroupUnstarted
)

// DisplayGroup is the display classification of a ticket. Level is the
// priority level and is meaningful only when Kind is GroupNumbered.
type DisplayGroup struct {
	Kind  GroupKind
	Level int64
}

// Group classifies a ticket for display. A ticket whose start_time is in the
// future is Unstarted regardless of its stored priority; otherwise it falls
// under its explicit priority, or Unprioritized without one. Classification
// never modifies the ticket.
func Group(t *Ticket, now time.Time) DisplayGroup {
	switch {
	case t.StartTime != nil && t.StartTime.After(now):
		return DisplayGroup{Kind: GroupUnstarted}
	case t.Priority != nil && *t.Priority >= 1:
		return DisplayGroup{Kind: GroupNumbered, Level: *t.Priority}
	default:
		return DisplayGroup{Kind: GroupUnprioritized}
	}
}
```

- [ ] **Step 4: Run test to verify it passes**

Run: `just test -run TestGroup ./internal/tickets/...`
Expected: PASS

- [ ] **Step 5: Lint and commit**

```bash
just lint
git add internal/tickets/sort.go internal/tickets/sort_test.go
git commit -m "feat: add display-group classifier to internal/tickets"
```

---

### Task 2: `internal/tickets` SortForDisplay sorts by group

**Files:**
- Modify: `internal/tickets/sort.go:8-38` (SortForDisplay)
- Test: `internal/tickets/sort_test.go`

- [ ] **Step 1: Write the failing test**

Append to `internal/tickets/sort_test.go` (note: `Ticket.ID` is a `uuid.UUID`; add `"github.com/google/uuid"` to the imports):

```go
func TestSortForDisplayGroupOrder(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 8, 3, 12, 0, 0, 0, time.UTC)

	past := now.Add(-1 * time.Hour)
	soon := now.Add(1 * time.Hour)
	later := now.Add(2 * time.Hour)

	int64p := func(n int64) *int64 { return &n }

	id := func(b byte) uuid.UUID {
		var u uuid.UUID

		u[0] = b

		return u
	}

	tix := []tickets.Ticket{
		{ID: id(6), StartTime: &later},                       // unstarted, later
		{ID: id(4), StartTime: &past},                        // started, no priority -> unprioritized
		{ID: id(5), StartTime: &soon, Priority: int64p(1)},   // unstarted despite P1, sooner
		{ID: id(2), Priority: int64p(3)},                     // P3
		{ID: id(3)},                                          // unprioritized
		{ID: id(1), Priority: int64p(1), StartTime: &past},   // started P1
	}

	tickets.SortForDisplay(tix, now)

	// P1, P3, unprioritized (by ID), unstarted (by start_time asc).
	wantOrder := []byte{1, 2, 3, 4, 5, 6}

	for i, want := range wantOrder {
		if tix[i].ID[0] != want {
			t.Errorf("position %d: got id starting %d, want %d", i, tix[i].ID[0], want)
		}
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `just test -run TestSortForDisplayGroupOrder ./internal/tickets/...`
Expected: FAIL — old sort promotes the past-start ticket to P2 and sorts unstarted tickets as unprioritized

- [ ] **Step 3: Rewrite SortForDisplay**

Replace `SortForDisplay` in `internal/tickets/sort.go` and add `compareStartTimes`:

```go
// SortForDisplay sorts tickets for display: by group (numbered priorities,
// then unprioritized, then unstarted), by level within numbered groups, by
// start_time then ID within the unstarted group, and by order then ID
// otherwise.
func SortForDisplay(tix []Ticket, now time.Time) {
	sort.SliceStable(tix, func(i, j int) bool {
		gi, gj := Group(&tix[i], now), Group(&tix[j], now)

		if gi.Kind != gj.Kind {
			return gi.Kind < gj.Kind
		}

		if gi.Kind == GroupNumbered && gi.Level != gj.Level {
			return gi.Level < gj.Level
		}

		if gi.Kind == GroupUnstarted {
			if v := compareStartTimes(tix[i].StartTime, tix[j].StartTime); v != 0 {
				return v < 0
			}

			return tix[i].ID.String() < tix[j].ID.String()
		}

		oi, oj := tix[i].Order, tix[j].Order
		switch {
		case oi != nil && oj != nil:
			if *oi != *oj {
				return *oi < *oj
			}
		case oi != nil:
			return true
		case oj != nil:
			return false
		}

		return tix[i].ID.String() < tix[j].ID.String()
	})
}

// compareStartTimes compares two optional start times for ascending sort,
// with nil sorting last.
func compareStartTimes(a, b *time.Time) int {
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
	default:
		return 0
	}
}
```

- [ ] **Step 4: Run the package tests**

Run: `just test ./internal/tickets/...`
Expected: `TestSortForDisplayGroupOrder` PASSES. `TestEffectivePriority` still passes (untouched until Task 4). If any other test in the package fails, fix per new semantics before committing.

- [ ] **Step 5: Lint and commit**

```bash
just lint
git add internal/tickets/sort.go internal/tickets/sort_test.go
git commit -m "feat: sort internal tickets by display group"
```

---

### Task 3: Recurrence preserves priority and order

**Files:**
- Modify: `internal/tickets/recurrence.go:145-171` (applyRecurrence)
- Test: `internal/tickets/recurrence_test.go:162-297` (TestApplyRecurrence)

- [ ] **Step 1: Update the tests to expect preservation**

In `internal/tickets/recurrence_test.go`:

In subtest `"daily start-only ticket advances to first future day and clears state"` (line 170): rename to `"daily start-only ticket advances to first future day and clears completed_at"` and replace the Priority/Order assertions (lines 200-206) with:

```go
		if ticket.Priority == nil || *ticket.Priority != 3 {
			t.Errorf("Priority not preserved: %v", ticket.Priority)
		}

		if ticket.Order == nil || *ticket.Order != 1.5 {
			t.Errorf("Order not preserved: %v", ticket.Order)
		}
```

In subtest `"nil anchor skips advance, still clears state"` (line 269): rename to `"nil anchor skips advance, still clears completed_at"` and replace the Priority assertion (lines 293-295) with:

```go
		if ticket.Priority == nil || *ticket.Priority != 3 {
			t.Errorf("Priority not preserved: %v", ticket.Priority)
		}
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `just test -run TestApplyRecurrence ./internal/tickets/...`
Expected: FAIL — "Priority not preserved: <nil>" in both subtests

- [ ] **Step 3: Update applyRecurrence**

In `internal/tickets/recurrence.go`, replace the doc comment and the clearing block. The function becomes:

```go
// applyRecurrence shifts start_time forward to the next future occurrence
// relative to `now`, then clears completed_at. The stored priority and order
// are preserved — the ticket displays as Unstarted until the new start_time
// arrives, then reappears under its retained priority. The anchor is not
// touched. Caller must have already verified the trigger fires
// (old.CompletedAt nil, merged.CompletedAt non-nil, recurrence set).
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
}
```

- [ ] **Step 4: Run tests to verify they pass**

Run: `just test ./internal/tickets/...`
Expected: PASS (all package tests — check `close_recurring_test.go` too; it tests close-time validation, not clearing, so it should be unaffected)

- [ ] **Step 5: Lint and commit**

```bash
just lint
git add internal/tickets/recurrence.go internal/tickets/recurrence_test.go
git commit -m "feat: recurrence completion preserves priority and order"
```

---

### Task 4: Web filters use the classifier; delete EffectivePriority

**Files:**
- Modify: `web/handlers_priorities.go:146-220` (filters and bucketing)
- Modify: `internal/tickets/sort.go` (delete `EffectivePriority`, `isPriorityTwo`, and the `priorityOne`/`priorityTwo`/`explicitPriorityFloor` constants)
- Test: `web/handlers_priorities_internal_test.go`
- Test: `internal/tickets/sort_test.go` (delete `TestEffectivePriority` — superseded by `TestGroup`)

- [ ] **Step 1: Update the web filter tests**

In `web/handlers_priorities_internal_test.go`, replace `TestUnprioritizedTickets` (lines 80-115) with:

```go
func TestUnprioritizedTickets(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 8, 3, 12, 0, 0, 0, time.UTC)

	int64p := func(n int64) *int64 { return &n }
	past := now.Add(-time.Hour)
	future := now.Add(time.Hour)

	noSignals := tickets.Ticket{ID: uuid.New()}
	noSignals2 := tickets.Ticket{ID: uuid.New()}
	pastStart := tickets.Ticket{ID: uuid.New(), StartTime: &past}

	tix := []tickets.Ticket{
		{ID: uuid.New(), Priority: int64p(1)},   // explicit P1, excluded
		{ID: uuid.New(), StartTime: &future},    // unstarted, excluded
		{ID: uuid.New(), Priority: int64p(7)},   // explicit P7, excluded
		noSignals,
		noSignals2,
		pastStart, // started with no priority — now unprioritized
	}

	got := unprioritizedTickets(tix, now)

	want := []uuid.UUID{noSignals.ID, noSignals2.ID, pastStart.ID}

	if len(got) != len(want) {
		t.Fatalf("got %d tickets, want %d", len(got), len(want))
	}

	for i, id := range want {
		if got[i].ID != id {
			t.Errorf("position %d: got %s, want %s", i, got[i].ID, id)
		}
	}
}

func TestUnstartedTickets(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 8, 3, 12, 0, 0, 0, time.UTC)

	int64p := func(n int64) *int64 { return &n }
	past := now.Add(-time.Hour)
	future := now.Add(time.Hour)

	plain := tickets.Ticket{ID: uuid.New(), StartTime: &future}
	prioritized := tickets.Ticket{ID: uuid.New(), StartTime: &future, Priority: int64p(2)}

	tix := []tickets.Ticket{
		{ID: uuid.New(), Priority: int64p(1)}, // started P1, excluded
		{ID: uuid.New(), StartTime: &past},    // started, excluded
		plain,
		prioritized, // unstarted despite explicit priority
	}

	got := unstartedTickets(tix, now)

	want := []uuid.UUID{plain.ID, prioritized.ID}

	if len(got) != len(want) {
		t.Fatalf("got %d tickets, want %d", len(got), len(want))
	}

	for i, id := range want {
		if got[i].ID != id {
			t.Errorf("position %d: got %s, want %s", i, got[i].ID, id)
		}
	}
}

func TestBucketByPriorityExcludesUnstarted(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 8, 3, 12, 0, 0, 0, time.UTC)

	int64p := func(n int64) *int64 { return &n }
	future := now.Add(time.Hour)

	tix := []tickets.Ticket{
		{ID: uuid.New(), Priority: int64p(1)},
		{ID: uuid.New(), Priority: int64p(2), StartTime: &future}, // unstarted, must not count
	}

	got := bucketByPriority(tix, now)

	if len(got) != 1 || got[0].Level != 1 || got[0].Count != 1 {
		t.Errorf("bucketByPriority = %+v, want one P1 bucket with count 1", got)
	}
}
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `just test -run 'TestUnprioritizedTickets|TestUnstartedTickets|TestBucketByPriorityExcludesUnstarted' ./web/...`
Expected: FAIL — `undefined: unstartedTickets`, and `TestUnprioritizedTickets` fails on the past-start ticket

- [ ] **Step 3: Rewrite the web filters**

In `web/handlers_priorities.go`, replace `matchingPriorityTickets`, `unprioritizedTickets`, and the classification loop in `bucketByPriority`, and add `unstartedTickets`:

```go
// matchingPriorityTickets returns the open tickets displayed at priority
// level.
func matchingPriorityTickets(open []tickets.Ticket, level int64, now time.Time) []tickets.Ticket {
	matches := make([]tickets.Ticket, 0)

	for i := range open {
		g := tickets.Group(&open[i], now)
		if g.Kind == tickets.GroupNumbered && g.Level == level {
			matches = append(matches, open[i])
		}
	}

	return matches
}

// unprioritizedTickets returns the open, started tickets with no explicit
// priority.
func unprioritizedTickets(open []tickets.Ticket, now time.Time) []tickets.Ticket {
	return ticketsInGroup(open, tickets.GroupUnprioritized, now)
}

// unstartedTickets returns the open tickets whose start_time is in the
// future, regardless of stored priority.
func unstartedTickets(open []tickets.Ticket, now time.Time) []tickets.Ticket {
	return ticketsInGroup(open, tickets.GroupUnstarted, now)
}

// ticketsInGroup returns the open tickets classified into kind.
func ticketsInGroup(open []tickets.Ticket, kind tickets.GroupKind, now time.Time) []tickets.Ticket {
	matches := make([]tickets.Ticket, 0)

	for i := range open {
		if tickets.Group(&open[i], now).Kind == kind {
			matches = append(matches, open[i])
		}
	}

	return matches
}
```

And in `bucketByPriority`, replace the counting loop body:

```go
	for i := range tix {
		g := tickets.Group(&tix[i], now)
		if g.Kind != tickets.GroupNumbered {
			continue
		}

		counts[g.Level]++
	}
```

- [ ] **Step 4: Delete the superseded internal API**

In `internal/tickets/sort.go`, delete `EffectivePriority`, `isPriorityTwo`, and the constant block containing `priorityOne`, `priorityTwo`, `explicitPriorityFloor`. In `internal/tickets/sort_test.go`, delete `TestEffectivePriority`.

Verify no remaining callers: `grep -rn "EffectivePriority" --include="*.go" .` must return nothing.

- [ ] **Step 5: Run tests**

Run: `just test ./web/... ./internal/tickets/...`
Expected: PASS

- [ ] **Step 6: Lint and commit**

```bash
just lint
git add web/handlers_priorities.go web/handlers_priorities_internal_test.go internal/tickets/sort.go internal/tickets/sort_test.go
git commit -m "feat: web priority pages classify by display group"
```

---

### Task 5: Web unstarted page, route, and index link

**Files:**
- Modify: `web/handlers.go:77-84` (pageData — add `UnstartedCount int` next to `UnprioritizedCount`)
- Modify: `web/handlers_priorities.go:29-49` (prioritiesIndex) and add `unstartedPage` handler
- Modify: `web/server.go:185-187` (route)
- Create: `web/templates/unstarted_page.html`
- Modify: `web/templates/priorities_list_page.html`
- Test: `web/handlers_priorities_partial_internal_test.go`

- [ ] **Step 1: Write the failing template/handler tests**

Append to `web/handlers_priorities_partial_internal_test.go` (this file already has `newTestHandlers`; match its existing imports):

```go
func TestUnstartedPartial_RendersRows(t *testing.T) {
	t.Parallel()

	h := newTestHandlers(t, time.Now)

	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/priority/unstarted", http.NoBody)
	w := httptest.NewRecorder()

	child := tickets.Ticket{ID: uuid.New(), Description: "future ticket"}

	h.render(w, r, "unstarted_partial.html", pageData{
		Title:        "Unstarted",
		PriorityRows: []priorityRow{{Ticket: child}},
	})

	body := w.Body.String()

	for _, want := range []string{"future ticket", "/tickets/" + child.ID.String()} {
		if !strings.Contains(body, want) {
			t.Errorf("partial missing %q; got %q", want, body)
		}
	}

	if strings.Contains(body, "No unstarted tickets.") {
		t.Errorf("empty state rendered despite rows; got %q", body)
	}
}

func TestUnstartedSwap_IncludesOOBTitle(t *testing.T) {
	t.Parallel()

	h := newTestHandlers(t, time.Now)

	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/priority/unstarted", http.NoBody)
	w := httptest.NewRecorder()

	h.render(w, r, "unstarted_swap", pageData{Title: "Unstarted"})

	body := w.Body.String()
	if !strings.Contains(body, `hx-swap-oob="true"`) {
		t.Fatalf("swap missing oob title; got %q", body)
	}
}

func TestPrioritiesListPage_UnstartedLink(t *testing.T) {
	t.Parallel()

	h := newTestHandlers(t, time.Now)

	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/priority", http.NoBody)
	w := httptest.NewRecorder()

	h.render(w, r, "priorities_list_page.html", pageData{
		Title:          "Priorities",
		UnstartedCount: 2,
	})

	body := w.Body.String()

	if !strings.Contains(body, "/priority/unstarted") {
		t.Errorf("index missing unstarted link; got %q", body)
	}

	if !strings.Contains(body, "(2)") {
		t.Errorf("index missing unstarted count; got %q", body)
	}
}
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `just test -run 'TestUnstarted|TestPrioritiesListPage_UnstartedLink' ./web/...`
Expected: FAIL — `UnstartedCount` undefined / template `unstarted_partial.html` not found

- [ ] **Step 3: Implement**

1. `web/handlers.go`: in the `pageData` struct, directly under `UnprioritizedCount int`, add:

```go
	UnstartedCount     int
```

2. Create `web/templates/unstarted_page.html` (mirrors `unprioritized_page.html`):

```html
{{define "unstarted_partial.html"}}
<div class="page-header">
  <h1 class="page-title-desktop">Unstarted</h1>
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
    </a>
  </li>
  {{end}}
</ul>
{{else}}
<p class="empty">No unstarted tickets.</p>
{{end}}
{{end}}

{{define "unstarted_page.html"}}
<!DOCTYPE html>
<html lang="en">
<head>
  {{template "head" .}}
  <title>Unstarted - slowmonster</title>
</head>
<body>
  {{template "nav" .}}
  <main>
    {{template "running_banner" .}}
    {{template "unstarted_partial.html" .}}
  </main>
  {{template "footer" .}}
</body>
</html>
{{end}}

{{define "unstarted_swap"}}{{template "oob_title" .}}{{template "unstarted_partial.html" .}}{{end}}
```

3. `web/templates/priorities_list_page.html`: change the outer condition (line 15) to

```html
    {{if or .PriorityLevels .UnprioritizedCount .UnstartedCount}}
```

and after the `UnprioritizedCount` block (after line 28's `{{end}}`) add:

```html
      {{if .UnstartedCount}}
      <li>
        <a href="/priority/unstarted" hx-get="/priority/unstarted" hx-target="main" hx-push-url="true">Unstarted</a>
        <span class="muted">({{.UnstartedCount}})</span>
      </li>
      {{end}}
```

4. `web/handlers_priorities.go`: in `prioritiesIndex`, add `UnstartedCount: len(unstartedTickets(open, now)),` to the `pageData` literal. Add the handler (below `unprioritizedPage`):

```go
// unstartedPage renders a flat list of all open tickets whose start_time is
// in the future, soonest first.
func (h *handlers) unstartedPage(w http.ResponseWriter, r *http.Request) {
	userID := userIDFromRequest(r)

	all, err := tickets.GetTicketsByUserID(r.Context(), userID)
	if err != nil {
		h.serverError(r.Context(), w, "loading tickets", err)

		return
	}

	matches := unstartedTickets(filterOpen(all), time.Now())

	ids := make([]uuid.UUID, 0, len(matches))
	for i := range matches {
		ids = append(ids, matches[i].ID)
	}

	ancestorsByID, err := tickets.GetAncestorsForMany(r.Context(), userID, ids)
	if err != nil {
		h.serverError(r.Context(), w, "loading breadcrumb ancestors", err)

		return
	}

	rows := buildPriorityRows(matches, ancestorsByID)
	sortPriorityRows(rows)

	data := pageData{
		Title:        "Unstarted",
		ActiveNav:    "priorities",
		PriorityRows: rows,
	}

	if isHTMX(r) {
		h.render(w, r, "unstarted_swap", data)

		return
	}

	h.render(w, r, "unstarted_page.html", data)
}
```

(`sortPriorityRows` already sorts start_time ascending then ID — exactly the spec's unstarted ordering.)

5. `web/server.go`: after the `/priority/unprioritized` route (line 186), add:

```go
	mux.Handle("GET /priority/unstarted", h.requireAuth(http.HandlerFunc(h.unstartedPage)))
```

(Literal segments take precedence over `/priority/{n}` in Go 1.22+ ServeMux regardless of registration order.)

- [ ] **Step 4: Run tests**

Run: `just test ./web/...`
Expected: PASS

- [ ] **Step 5: Lint and commit**

```bash
just lint
git add web/handlers.go web/handlers_priorities.go web/server.go web/templates/unstarted_page.html web/templates/priorities_list_page.html web/handlers_priorities_partial_internal_test.go
git commit -m "feat: add unstarted page to web priorities"
```

---

### Task 6: `slowmo/tickets` classifier and sort

**Files:**
- Modify: `slowmo/tickets/sort.go` (full rewrite of the classification half)
- Test: `slowmo/tickets/sort_test.go`

- [ ] **Step 1: Rewrite the sort tests**

In `slowmo/tickets/sort_test.go`:

Replace `TestSortForDisplay` (lines 15-43) with:

```go
func TestSortForDisplay(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 8, 3, 12, 0, 0, 0, time.UTC)
	yesterday := now.Add(-24 * time.Hour).UnixNano()
	tomorrow := now.Add(24 * time.Hour).UnixNano()

	tix := []*api.Ticket{
		{Id: "fff", Description: "Unstarted", StartTime: &tomorrow},
		{Id: "eee", Description: "No conditions"},
		{Id: "ddd", Description: "Started, no priority", StartTime: &yesterday},
		{Id: "ccc", Description: "Priority 3", Priority: int64Ptr(3)},
		{Id: "bbb", Description: "Priority 2", Priority: int64Ptr(2)},
		{Id: idAAA, Description: "Priority 1", Priority: int64Ptr(1)},
	}

	tickets.SortForDisplay(tix, now)

	// Numbered groups ascending, then unprioritized (ddd, eee by ID), then
	// unstarted last.
	expected := []string{idAAA, "bbb", "ccc", "ddd", "eee", "fff"}

	for i, tt := range tix {
		if tt.GetId() != expected[i] {
			t.Errorf("position %d: got %s, want %s", i, tt.GetId(), expected[i])
		}
	}
}
```

Replace `TestSortForDisplayStartTimePromotesToPriority2` (lines 66-83) with:

```go
func TestSortForDisplayUnstartedSortsLastByStartTime(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 8, 3, 12, 0, 0, 0, time.UTC)
	soon := now.Add(1 * time.Hour).UnixNano()
	later := now.Add(2 * time.Hour).UnixNano()

	// The prioritized-but-unstarted ticket sorts after everything started,
	// and unstarted tickets order by start time (soonest first), not ID.
	tix := []*api.Ticket{
		{Id: idAAA, Description: "Unstarted later", StartTime: &later},
		{Id: "ccc", Description: "Unstarted soon, P1", StartTime: &soon, Priority: int64Ptr(1)},
		{Id: "bbb", Description: "No conditions"},
	}

	tickets.SortForDisplay(tix, now)

	expected := []string{"bbb", "ccc", idAAA}
	for i, tt := range tix {
		if tt.GetId() != expected[i] {
			t.Errorf("position %d: got %s, want %s", i, tt.GetId(), expected[i])
		}
	}
}
```

Keep `TestSortForDisplayOrderWithinGroup`, `TestSortForDisplayOrderedBeforeUnordered`, `TestSortForDisplayEmpty` unchanged.

- [ ] **Step 2: Run tests to verify they fail**

Run: `just test -run TestSortForDisplay ./slowmo/tickets/...`
Expected: FAIL — old sort promotes started tickets to P2 and mixes unstarted with unprioritized

- [ ] **Step 3: Rewrite `slowmo/tickets/sort.go`**

Replace the whole file body below the imports with:

```go
// groupKind identifies which display group a ticket belongs to. Declaration
// order is display order: numbered priorities, then unprioritized, then
// unstarted.
type groupKind int

const (
	groupNumbered groupKind = iota
	groupUnprioritized
	groupUnstarted
)

// displayGroup is the display classification of an API ticket. level is
// meaningful only when kind is groupNumbered.
type displayGroup struct {
	kind  groupKind
	level int64
}

// apiGroup classifies an API ticket for display, mirroring
// internal/tickets.Group: a future start_time means unstarted regardless of
// stored priority; otherwise the explicit priority, or unprioritized without
// one.
func apiGroup(t *api.Ticket, now time.Time) displayGroup {
	switch {
	case startsAfter(t, now):
		return displayGroup{kind: groupUnstarted}
	case t.Priority != nil && t.GetPriority() >= 1:
		return displayGroup{kind: groupNumbered, level: t.GetPriority()}
	default:
		return displayGroup{kind: groupUnprioritized}
	}
}

// startsAfter reports whether the ticket's start time is strictly after now.
func startsAfter(t *api.Ticket, now time.Time) bool {
	return t.StartTime != nil && time.Unix(0, t.GetStartTime()).After(now)
}

// SortForDisplay sorts tickets for display: by group (numbered priorities,
// then unprioritized, then unstarted), by level within numbered groups, by
// start_time then ID within the unstarted group, and by order then ID
// otherwise.
func SortForDisplay(tix []*api.Ticket, now time.Time) {
	sort.SliceStable(tix, func(i, j int) bool {
		gi, gj := apiGroup(tix[i], now), apiGroup(tix[j], now)

		if gi.kind != gj.kind {
			return gi.kind < gj.kind
		}

		if gi.kind == groupNumbered && gi.level != gj.level {
			return gi.level < gj.level
		}

		if gi.kind == groupUnstarted {
			if tix[i].GetStartTime() != tix[j].GetStartTime() {
				return tix[i].GetStartTime() < tix[j].GetStartTime()
			}

			return tix[i].GetId() < tix[j].GetId()
		}

		oi, oj := tix[i].Order, tix[j].Order
		switch {
		case oi != nil && oj != nil:
			if *oi != *oj {
				return *oi < *oj
			}
		case oi != nil:
			return true
		case oj != nil:
			return false
		}

		return tix[i].GetId() < tix[j].GetId()
	})
}
```

This deletes `apiEffectivePriority`, `hasPriorityValue`, and `startedBy`. (The `priorityOne`/`priorityTwo`/`priorityThree` constants live in `reorder.go` and are still used there until Task 7 — do not touch them here.)

- [ ] **Step 4: Run the package build and sort tests**

Run: `just test -run TestSortForDisplay ./slowmo/tickets/...`
Expected: PASS. (Other tests in the package still pass — reorder.go is unchanged so far.)

- [ ] **Step 5: Lint and commit**

```bash
just lint
git add slowmo/tickets/sort.go slowmo/tickets/sort_test.go
git commit -m "feat: sort CLI tickets by display group"
```

---

### Task 7: Reorder page renders an `# Unstarted` section

**Files:**
- Modify: `slowmo/tickets/reorder.go:20-36` (constants, ticketGroup), `100-247` (grouping)
- Test: `slowmo/tickets/reorder_test.go`

- [ ] **Step 1: Update the reorder tests that encode the old grouping**

In `slowmo/tickets/reorder_test.go`:

Replace `TestReorderStartTimeBeforeNowGoesToPriority2` (lines 294-326) with:

```go
func TestReorderStartedTicketIsUnprioritized(t *testing.T) {
	t.Parallel()

	now := time.Now()
	yesterday := now.Add(-24 * time.Hour).UnixNano()

	c := &TestTicketClient{
		Tickets: []*api.Ticket{
			{Id: idAAA, Description: "Already started", StartTime: &yesterday},
			{Id: "bbb", Description: "Priority 3 ticket", Priority: int64Ptr(3)},
		},
	}
	u := testhelper.NewReturner()

	// The started ticket has no explicit priority, so it renders under
	// Unprioritized; the user promotes it to Priority 1 by moving the line.
	u.SetEdits(
		[]byte("# Priority 3\nbbb: Priority 3 ticket\n\n# Unprioritized\naaa: Already started\n"),
		[]byte("# Priority 1\naaa: Already started\n\n# Priority 3\nbbb: Priority 3 ticket\n"),
	)

	if err := tickets.ReorderTickets(t.Context(), c, u); err != nil {
		t.Fatalf("ReorderTickets failed: %v", err)
	}

	if len(c.ReorderedOrders) != 2 {
		t.Fatalf("expected 2 orders, got %d", len(c.ReorderedOrders))
	}

	if c.ReorderedOrders[0].TicketID != idAAA || c.ReorderedOrders[0].Priority != 1 {
		t.Errorf("expected aaa promoted to priority 1, got %+v", c.ReorderedOrders[0])
	}
}
```

Replace the golden content in `TestReorderGroupingWithMixedConditions` (line 420) — `ddd` (started, no priority) now lands in Unprioritized alongside `fff`, sorted by ID:

```go
	expectedContent := "# Priority 1\naaa: Priority 1\n\n# Priority 2\nccc: Priority 2\n\n# Priority 3\neee: Priority 3\n\n# Unprioritized\nddd: Started\nfff: No conditions\n"
```

Replace the golden content in `TestReorderPriority1StartedTicketNotDuplicated` (line 451) — `bbb` (started, no priority) is now unprioritized; update the comment accordingly:

```go
	// aaa is started, so its explicit priority 1 applies; bbb has no
	// priority and renders under Unprioritized.
	expectedContent := "# Priority 1\naaa: P1 and started\n\n# Unprioritized\nbbb: Started\n"
```

Add a new rendering test:

```go
func TestBuildReorderPageUnstartedSection(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 8, 3, 12, 0, 0, 0, time.UTC)
	soon := now.Add(1 * time.Hour).UnixNano()
	later := now.Add(2 * time.Hour).UnixNano()

	openTickets := []*api.Ticket{
		{Id: "ccc", Description: "Later", StartTime: &later},
		{Id: "bbb", Description: "Soon but prioritized", StartTime: &soon, Priority: int64Ptr(4)},
		{Id: idAAA, Description: "Priority 1", Priority: int64Ptr(1)},
	}

	got := tickets.BuildReorderPage(openTickets, now, func(t *api.Ticket) string { return t.GetId() })

	// Unstarted renders last, sorted by start time ascending — including the
	// ticket that carries an explicit priority.
	want := "# Priority 1\naaa: Priority 1\n\n# Unstarted\nbbb: Soon but prioritized\nccc: Later\n"
	if got != want {
		t.Errorf("BuildReorderPage:\n got: %q\nwant: %q", got, want)
	}
}
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `just test -run 'TestReorder|TestBuildReorderPage' ./slowmo/tickets/...`
Expected: FAIL — old grouping puts started tickets in `# Priority 2` and unstarted tickets in `# Unprioritized`

- [ ] **Step 3: Rewrite the grouping in `slowmo/tickets/reorder.go`**

1. Constants (replace lines 20-30):

```go
const (
	sectionPrefix       = "# Priority "
	unprioritizedHeader = "# Unprioritized"
	unstartedHeader     = "# Unstarted"
)
```

(The `priorityOne`/`priorityTwo`/`priorityThree` constants are deleted — the classifier replaced their last uses.)

2. Replace the `ticketGroup` type:

```go
// ticketGroup holds one rendered section: its kind, the priority level for
// numbered sections, and the tickets in the group.
type ticketGroup struct {
	Kind     groupKind
	Priority int64 // meaningful only when Kind == groupNumbered
	Tickets  []*api.Ticket
}
```

3. Replace `groupTickets`, `assignGroup1`, `assignGroup2`, `assignHigherGroups`, `remainingTickets`, and `assembleGroups` (lines 100-247) with:

```go
// groupTickets assigns open tickets to display groups: numbered priorities
// ascending, then unprioritized, then unstarted (future start_time).
func groupTickets(tickets []*api.Ticket, now time.Time) []ticketGroup {
	numbered := make(map[int64][]*api.Ticket)

	var unprioritized, unstarted []*api.Ticket

	for _, t := range tickets {
		g := apiGroup(t, now)
		switch g.kind {
		case groupNumbered:
			numbered[g.level] = append(numbered[g.level], t)
		case groupUnprioritized:
			unprioritized = append(unprioritized, t)
		case groupUnstarted:
			unstarted = append(unstarted, t)
		}
	}

	return assembleGroups(numbered, unprioritized, unstarted)
}

// assembleGroups builds the ordered, non-empty list of ticket groups.
func assembleGroups(numbered map[int64][]*api.Ticket, unprioritized, unstarted []*api.Ticket) []ticketGroup {
	levels := make([]int64, 0, len(numbered))
	for p := range numbered {
		levels = append(levels, p)
	}

	slices.Sort(levels)

	var groups []ticketGroup

	for _, p := range levels {
		tix := numbered[p]
		SortByOrder(tix)
		groups = append(groups, ticketGroup{Kind: groupNumbered, Priority: p, Tickets: tix})
	}

	if len(unprioritized) > 0 {
		SortByOrder(unprioritized)
		groups = append(groups, ticketGroup{Kind: groupUnprioritized, Tickets: unprioritized})
	}

	if len(unstarted) > 0 {
		sortByStartTime(unstarted)
		groups = append(groups, ticketGroup{Kind: groupUnstarted, Tickets: unstarted})
	}

	return groups
}

// sortByStartTime sorts tickets by start time ascending (nil last), falling
// back to ID.
func sortByStartTime(tickets []*api.Ticket) {
	sort.SliceStable(tickets, func(i, j int) bool {
		si, sj := tickets[i].StartTime, tickets[j].StartTime
		switch {
		case si != nil && sj != nil:
			if *si != *sj {
				return *si < *sj
			}
		case si != nil:
			return true
		case sj != nil:
			return false
		}

		return tickets[i].GetId() < tickets[j].GetId()
	})
}
```

4. In `formatGroupedTickets`, replace the header rendering (lines 285-289) with:

```go
		switch g.Kind {
		case groupNumbered:
			fmt.Fprintf(&b, "%s%d\n", sectionPrefix, g.Priority)
		case groupUnprioritized:
			fmt.Fprintln(&b, unprioritizedHeader)
		case groupUnstarted:
			fmt.Fprintln(&b, unstartedHeader)
		}
```

- [ ] **Step 4: Run tests**

Run: `just test ./slowmo/tickets/...`
Expected: `TestBuildReorderPageUnstartedSection` and the updated reorder tests PASS. `TestReorderUnprioritizedSection` and the parse tests still pass (`ParseReorderPage` treats the unknown `# Unstarted` header as an unrecognized line until Task 8 — if any parse test breaks here, note it and fix in Task 8, not by hacking grouping).

Also run: `just test ./slowmo/sync/...`
Expected: PASS (sync renders pages through `BuildReorderPage`; its golden assertions only check explicit-priority sections).

- [ ] **Step 5: Lint and commit**

```bash
just lint
git add slowmo/tickets/reorder.go slowmo/tickets/reorder_test.go
git commit -m "feat: reorder page renders unstarted section"
```

---

### Task 8: `ParseReorderPage` understands the `# Unstarted` section

**Files:**
- Modify: `slowmo/tickets/reorder.go:309-394` (ParseReorderPage, collectClearIDs)
- Test: `slowmo/tickets/reorder_test.go`

- [ ] **Step 1: Write the failing tests**

Append to `slowmo/tickets/reorder_test.go`:

```go
func TestParseReorderPageUnstartedSectionIsUntouched(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 8, 3, 12, 0, 0, 0, time.UTC)
	soon := now.Add(1 * time.Hour).UnixNano()

	// An unstarted ticket carrying priority 4: an unedited round trip must
	// neither reorder nor clear it.
	openTickets := []*api.Ticket{
		{Id: idAAA, Description: "Priority 1", Priority: int64Ptr(1)},
		{Id: "bbb", Description: "Unstarted P4", StartTime: &soon, Priority: int64Ptr(4)},
	}

	page := tickets.BuildReorderPage(openTickets, now, func(t *api.Ticket) string { return t.GetId() })

	orders, clearIDs, err := tickets.ParseReorderPage(page, map[string]bool{idAAA: true, "bbb": true})
	if err != nil {
		t.Fatalf("ParseReorderPage failed: %v", err)
	}

	if len(orders) != 1 || orders[0].TicketID != idAAA {
		t.Errorf("expected only aaa in orders, got %+v", orders)
	}

	if len(clearIDs) != 0 {
		t.Errorf("expected no cleared IDs, got %v", clearIDs)
	}
}

func TestParseReorderPageMoveOutOfUnstartedAssignsPriority(t *testing.T) {
	t.Parallel()

	content := "# Priority 1\nbbb: Unstarted P4\n\n# Unstarted\n"

	orders, clearIDs, err := tickets.ParseReorderPage(content, map[string]bool{"bbb": true})
	if err != nil {
		t.Fatalf("ParseReorderPage failed: %v", err)
	}

	if len(orders) != 1 || orders[0].TicketID != "bbb" || orders[0].Priority != 1 {
		t.Errorf("expected bbb assigned priority 1, got %+v", orders)
	}

	if len(clearIDs) != 0 {
		t.Errorf("expected no cleared IDs, got %v", clearIDs)
	}
}

func TestParseReorderPageMoveIntoUnstartedLeavesTicketAlone(t *testing.T) {
	t.Parallel()

	// A started P1 ticket moved under # Unstarted: the section carries no
	// assignment, so the ticket is neither reordered nor cleared.
	content := "# Unstarted\naaa: Was P1\n"

	orders, clearIDs, err := tickets.ParseReorderPage(content, map[string]bool{idAAA: true})
	if err != nil {
		t.Fatalf("ParseReorderPage failed: %v", err)
	}

	if len(orders) != 0 {
		t.Errorf("expected no orders, got %+v", orders)
	}

	if len(clearIDs) != 0 {
		t.Errorf("expected no cleared IDs, got %v", clearIDs)
	}
}

func TestParseReorderPageDeletedUnstartedLineStillClears(t *testing.T) {
	t.Parallel()

	// Deleting a line entirely keeps the existing removal semantics: the
	// ticket's priority is cleared, unstarted or not.
	content := "# Priority 1\naaa: Priority 1\n"

	orders, clearIDs, err := tickets.ParseReorderPage(content, map[string]bool{idAAA: true, "bbb": true})
	if err != nil {
		t.Fatalf("ParseReorderPage failed: %v", err)
	}

	if len(orders) != 1 {
		t.Errorf("expected 1 order, got %+v", orders)
	}

	if len(clearIDs) != 1 || clearIDs[0] != "bbb" {
		t.Errorf("expected bbb cleared, got %v", clearIDs)
	}
}
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `just test -run TestParseReorderPage ./slowmo/tickets/...`
Expected: `TestParseReorderPageUnstartedSectionIsUntouched` and `TestParseReorderPageMoveIntoUnstartedLeavesTicketAlone` FAIL (unstarted-section lines currently fall into clearIDs). The other two may already pass — that's fine.

- [ ] **Step 3: Implement three-way section tracking**

In `slowmo/tickets/reorder.go`, replace `ParseReorderPage` and `collectClearIDs`:

```go
// sectionKind identifies how ticket lines in the current section are
// treated on push.
type sectionKind int

const (
	// sectionClear covers the # Unprioritized section and lines before any
	// header: tickets here get their priority cleared.
	sectionClear sectionKind = iota
	// sectionNumbered covers # Priority N sections: tickets are assigned
	// that priority and a global order.
	sectionNumbered
	// sectionUntouched covers the # Unstarted section: tickets here are
	// left exactly as they are — the section is a display grouping, not an
	// assignment.
	sectionUntouched
)

// ParseReorderPage parses edited reorder-page content with section headers.
// Returns ticket orders (with priority from section and overall order) and
// the IDs of tickets to be cleared: those whose lines were deleted, plus
// those listed under # Unprioritized. Lines under # Unstarted are left
// untouched — no order, no clear — so pushing an unedited page never
// modifies unstarted tickets. The IDs in the result are whatever identifier
// appeared in the content (full UUID or short ID); callers using short IDs
// are responsible for mapping them back to full IDs.
func ParseReorderPage(content string, validIDs map[string]bool) ([]client.TicketOrder, []string, error) {
	lines := strings.Split(strings.TrimRight(content, "\n"), "\n")

	var (
		orders       []client.TicketOrder
		section      = sectionClear
		sectionLevel int64
		orderCounter int64
		seenIDs      = make(map[string]bool)
		untouchedIDs = make(map[string]bool)
	)

	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}

		// Check for section header
		if strings.HasPrefix(line, sectionPrefix) {
			p, err := parsePriorityHeader(line)
			if err != nil {
				continue // skip unrecognized headers
			}

			section = sectionNumbered
			sectionLevel = p

			continue
		}

		if line == unprioritizedHeader {
			section = sectionClear

			continue
		}

		if line == unstartedHeader {
			section = sectionUntouched

			continue
		}

		// Parse ticket line
		id, _, found := strings.Cut(line, ":")
		if !found {
			continue // skip non-ticket lines
		}

		id = strings.TrimSpace(id)
		if !validIDs[id] {
			return nil, nil, fmt.Errorf("%w: %s", ErrUnknownTicketID, id)
		}

		orderCounter++
		seenIDs[id] = true

		switch section {
		case sectionNumbered:
			orders = append(orders, client.TicketOrder{
				TicketID: id,
				Priority: sectionLevel,
				Order:    orderCounter,
			})
		case sectionUntouched:
			untouchedIDs[id] = true
		case sectionClear:
			// Falls through to clearIDs via collectClearIDs.
		}
	}

	return orders, collectClearIDs(validIDs, seenIDs, untouchedIDs, orders), nil
}

// collectClearIDs returns the IDs whose priority should be cleared: tickets
// in the valid set that were never seen, plus tickets seen only in a
// clearing section (unprioritized or before any header). Tickets in the
// untouched set are never cleared.
func collectClearIDs(validIDs, seenIDs, untouchedIDs map[string]bool, orders []client.TicketOrder) []string {
	clearIDs := findMissingIDs(validIDs, seenIDs)

	orderedSet := make(map[string]bool, len(orders))
	for _, o := range orders {
		orderedSet[o.TicketID] = true
	}

	for id := range seenIDs {
		if !orderedSet[id] && !untouchedIDs[id] {
			clearIDs = append(clearIDs, id)
		}
	}

	return clearIDs
}
```

- [ ] **Step 4: Run tests**

Run: `just test ./slowmo/tickets/... ./slowmo/sync/...`
Expected: PASS, including all existing parse tests (empty editor still clears all; unprioritized section still clears)

- [ ] **Step 5: Lint and commit**

```bash
just lint
git add slowmo/tickets/reorder.go slowmo/tickets/reorder_test.go
git commit -m "feat: parse unstarted section as untouched on reorder push"
```

---

### Task 9: Full-repo verification sweep

**Files:** none new — verification and stale-reference cleanup only.

- [ ] **Step 1: Grep for stragglers**

```bash
grep -rn "EffectivePriority\|apiEffectivePriority\|isPriorityTwo\|assignGroup" --include="*.go" .
grep -rni "priority 2" --include="*.go" internal/ slowmo/ web/ | grep -vi "test\|Priority: 2\|priority=2"
```

Expected: no hits (first command), and no doc comments still describing the start_time-to-P2 promotion (second command). Fix anything found.

- [ ] **Step 2: Format, full tests, full lint**

```bash
just format
just test
just lint
```

Expected: all pass. If `just format` changed files, re-run `just test` before committing.

- [ ] **Step 3: Commit any cleanup**

```bash
git add -A
git commit -m "chore: cleanup after unstarted group redesign" # only if there are changes
```
