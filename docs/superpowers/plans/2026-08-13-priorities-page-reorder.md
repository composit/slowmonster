# Reorder Tickets on the Priority Page Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Let a user drag-reorder tickets within a single priority level on the web priority page (`/priorities/{n}`), persisting order with the existing `SetTicketOrders` semantics.

**Architecture:** Reuse the already-built drag stack — `web/static/drag.js` (SortableJS) posts the new ID order to `POST /tickets/reorder`, which calls `tickets.SetTicketOrders` (assigns a flat 1-based `order`, preserves priority). Two gaps to close: (1) the priority-page handler must sort by `order` so the saved order is reflected; (2) the priority list markup must expose `data-id` + a drag handle and `drag.js` must initialize on it.

**Tech Stack:** Go 1.26, `html/template`, `net/http`, SortableJS (already vendored via CDN in the shared `head` template), plain CSS.

## Global Constraints

- Every Go function takes `ctx context.Context` as its first parameter and threads it through; every returned error is checked. (The functions this plan adds are pure sort helpers with no I/O, so they take no `ctx` — consistent with the sibling `sortPriorityRows`/`compareNilLast` helpers already in the file.)
- `web/` renders server-side HTML from `embed.FS`; templates live in `web/templates/`, static assets in `web/static/`.
- Run tests with `just test ./web/...` (which is `go test -race`). Lint with `just lint` (golangci-lint + nilaway). Format with `just format` before committing.
- Do not edit `*.pb.go` (not relevant here).
- Commit messages follow the repo's conventional style (`feat(web): ...`, `test(web): ...`).

---

## File Structure

- `web/handlers_priorities.go` — add `sortPriorityRowsByOrder` + `compareNilLastFloat`; switch `priorityPage` to the new sort. (Leaves `sortPriorityRows`/`compareNilLast` untouched for the unprioritized/unstarted group pages.)
- `web/handlers_priorities_internal_test.go` — unit test for the new sort.
- `web/handlers_priorities_partial_internal_test.go` — render test for draggable rows.
- `web/templates/priority_page.html` — restructure the `<li>` row (handle + `.priority-row-body`).
- `web/static/drag.js` — broaden the SortableJS selector to include `.priority-list`.
- `web/static/style.css` — flex `.priority-list li`, add `.priority-row-body`, retarget the `.priority-list > li > a` selectors.

---

## Task 1: Honor `order` in the priority-page sort

**Files:**
- Modify: `web/handlers_priorities.go`
- Test: `web/handlers_priorities_internal_test.go`

**Interfaces:**
- Consumes: `priorityRow` struct (`{Ticket tickets.Ticket; Ancestors []tickets.Ticket}`), `tickets.Ticket` (has `ID uuid.UUID`, `Order *float64`, `StartTime *time.Time`), existing `compareNilLast(a, b *time.Time) int`.
- Produces: `sortPriorityRowsByOrder(rows []priorityRow)` (sorts in place); `compareNilLastFloat(a, b *float64) int`.

- [ ] **Step 1: Write the failing test**

Add to `web/handlers_priorities_internal_test.go` (the file already imports `time`, `uuid`, and `tickets`):

```go
func TestSortPriorityRowsByOrder(t *testing.T) {
	t.Parallel()

	id := func(b byte) uuid.UUID {
		var u uuid.UUID

		u[0] = b

		return u
	}

	ord := func(f float64) *float64 { return &f }

	timeAt := func(day int) *time.Time {
		v := time.Date(2026, 5, day, 0, 0, 0, 0, time.UTC)

		return &v
	}

	rows := []priorityRow{
		{Ticket: tickets.Ticket{ID: id(5), StartTime: timeAt(1)}}, // no order: after ordered rows
		{Ticket: tickets.Ticket{ID: id(1), Order: ord(2)}},
		{Ticket: tickets.Ticket{ID: id(2), Order: ord(1)}},
		{Ticket: tickets.Ticket{ID: id(4)}}, // no order, no start: last, id tiebreak
		{Ticket: tickets.Ticket{ID: id(3)}}, // no order, no start
	}

	sortPriorityRowsByOrder(rows)

	// order asc (2,1), then start_time present (5), then id asc among the rest (3,4).
	wantOrder := []byte{2, 1, 5, 3, 4}

	for i, want := range wantOrder {
		if rows[i].Ticket.ID[0] != want {
			t.Errorf("position %d: got id starting %d, want %d", i, rows[i].Ticket.ID[0], want)
		}
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `just test -run TestSortPriorityRowsByOrder ./web/...`
Expected: compile failure — `undefined: sortPriorityRowsByOrder`.

- [ ] **Step 3: Write the implementation**

In `web/handlers_priorities.go`, add these two functions (place `sortPriorityRowsByOrder` next to the existing `sortPriorityRows`, and `compareNilLastFloat` next to `compareNilLast`):

```go
// sortPriorityRowsByOrder orders rows within one priority level for display:
// explicit order asc (nil last), then start_time asc (nil last), then id asc.
// Unlike sortPriorityRows it honors the `order` assigned by drag-reordering:
// SetTicketOrders writes a flat sequence across the whole level, so the values
// are comparable within this page. Rows never reordered (nil order) fall back
// to the same start_time/id rule sortPriorityRows uses.
func sortPriorityRowsByOrder(rows []priorityRow) {
	sort.SliceStable(rows, func(i, j int) bool {
		ti, tj := rows[i].Ticket, rows[j].Ticket

		if v := compareNilLastFloat(ti.Order, tj.Order); v != 0 {
			return v < 0
		}

		if v := compareNilLast(ti.StartTime, tj.StartTime); v != 0 {
			return v < 0
		}

		return ti.ID.String() < tj.ID.String()
	})
}

// compareNilLastFloat returns a negative, zero, or positive integer comparing
// two optional order values. Nil sorts after a present value (so unordered
// tickets sink below manually ordered ones in an ascending sort).
func compareNilLastFloat(a, b *float64) int {
	switch {
	case a == nil && b == nil:
		return 0
	case a == nil:
		return 1
	case b == nil:
		return -1
	case *a < *b:
		return -1
	case *a > *b:
		return 1
	}

	return 0
}
```

Then, in `priorityPage`, change the sort call from:

```go
	rows := buildPriorityRows(matches, ancestorsByID)
	sortPriorityRows(rows)
```

to:

```go
	rows := buildPriorityRows(matches, ancestorsByID)
	sortPriorityRowsByOrder(rows)
```

(Leave the `sortPriorityRows(rows)` call inside `groupPage` unchanged — the unprioritized/unstarted pages keep their current behavior.)

- [ ] **Step 4: Run test to verify it passes**

Run: `just test -run TestSortPriorityRowsByOrder ./web/...`
Expected: PASS.

- [ ] **Step 5: Run the full web suite + lint + format**

Run: `just test ./web/...` — Expected: PASS (existing `TestSortPriorityRowsStartThenID` still green; `sortPriorityRows` unchanged).
Run: `just format` then `just lint` — Expected: no new issues.

- [ ] **Step 6: Commit**

```bash
git add web/handlers_priorities.go web/handlers_priorities_internal_test.go
git commit -m "feat(web): honor ticket order on the priority page

Add sortPriorityRowsByOrder (order asc nil-last, then start_time, then id)
and use it in priorityPage so drag-reordered tickets keep their saved order.
sortPriorityRows is left unchanged for the unprioritized/unstarted pages.

🤖 Generated with [Claude Code](https://claude.com/claude-code)

Co-Authored-By: Claude Code <noreply@anthropic.com>"
```

---

## Task 2: Make priority rows drag-reorderable

**Files:**
- Modify: `web/templates/priority_page.html`
- Modify: `web/static/drag.js`
- Modify: `web/static/style.css`
- Test: `web/handlers_priorities_partial_internal_test.go`

**Interfaces:**
- Consumes: `priority_partial.html` template rendered with `pageData{PriorityLevel, PriorityRows}`; each `priorityRow` exposes `.Ticket.ID`, `.Ticket.Description`, `.Ticket.Priority`, `.Ticket.CompletedAt`, `.Ancestors`.
- Produces: markup with `<li data-id="...">`, a `.drag-handle` child, and a `.priority-row-body` wrapper — the contract `drag.js` (`data-id` + `.drag-handle`) and the CSS rely on.

- [ ] **Step 1: Write the failing render test**

Add to `web/handlers_priorities_partial_internal_test.go` (already imports `net/http`, `httptest`, `strings`, `time`, `uuid`, `tickets`):

```go
// TestPriorityPartial_RendersDraggableRows pins the drag contract: each row
// exposes data-id + a drag handle, wrapped in a .priority-row-body so drag.js
// (SortableJS) can reorder it and the vertical breadcrumb/link layout survives.
func TestPriorityPartial_RendersDraggableRows(t *testing.T) {
	t.Parallel()

	h := newTestHandlers(t, time.Now)

	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/priority/2", http.NoBody)
	w := httptest.NewRecorder()

	tk := tickets.Ticket{ID: uuid.New(), Description: "reorder me"}

	h.render(w, r, "priority_partial.html", pageData{
		Title:         "Priority",
		PriorityLevel: 2,
		PriorityRows:  []priorityRow{{Ticket: tk}},
	})

	body := w.Body.String()

	for _, want := range []string{
		`data-id="` + tk.ID.String() + `"`,
		`class="drag-handle"`,
		`priority-row-body`,
		"reorder me",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("priority partial missing %q; got %q", want, body)
		}
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `just test -run TestPriorityPartial_RendersDraggableRows ./web/...`
Expected: FAIL — body lacks `data-id`/`drag-handle`/`priority-row-body`.

- [ ] **Step 3: Update the template**

In `web/templates/priority_page.html`, replace the `{{range .PriorityRows}}...{{end}}` row block inside `priority_partial.html` with:

```html
  {{range .PriorityRows}}
  <li id="ticket-{{.Ticket.ID}}" data-id="{{.Ticket.ID}}">
    <span class="drag-handle" aria-hidden="true">⠿</span>
    <div class="priority-row-body">
      {{if .Ancestors}}
      <div class="ancestor-path">
        {{range $i, $a := .Ancestors}}{{if $i}} › {{end}}<a href="/tickets/{{$a.ID}}" hx-get="/tickets/{{$a.ID}}" hx-target="main" hx-push-url="true">{{$a.Description}}</a>{{end}}
      </div>
      {{end}}
      <a href="/tickets/{{.Ticket.ID}}" hx-get="/tickets/{{.Ticket.ID}}" hx-target="main" hx-push-url="true">
        <span class="ticket-description{{if .Ticket.CompletedAt}} completed{{end}}">{{.Ticket.Description}}</span>
        {{if .Ticket.Priority}}<span class="badge priority">P{{.Ticket.Priority}}</span>{{end}}
      </a>
    </div>
  </li>
  {{end}}
```

(The `<ul class="priority-list">` opening tag is unchanged — do **not** add a `ticket-list` class.)

- [ ] **Step 4: Run the render test to verify it passes**

Run: `just test -run TestPriorityPartial_RendersDraggableRows ./web/...`
Expected: PASS.

- [ ] **Step 5: Broaden the drag.js selector**

In `web/static/drag.js`, change the one selector line:

```js
    document.querySelectorAll(".ticket-list").forEach(function (list) {
```

to:

```js
    document.querySelectorAll(".ticket-list, .priority-list").forEach(function (list) {
```

Nothing else in `drag.js` changes — it already reads `li.dataset.id`, POSTs `{ids}` to `/tickets/reorder`, and sends the CSRF header.

- [ ] **Step 6: Update the CSS**

In `web/static/style.css`:

Add a flex rule for the priority row and its body (place near the existing `.priority-list li` block around line 167-173):

```css
.priority-list li {
  display: flex; align-items: center; gap: var(--s-3); padding: 0 var(--s-2);
}
.priority-row-body { flex: 1; min-width: 0; }
```

Then retarget the two row-link selectors so they still match now that the link sits inside `.priority-row-body` rather than directly under `<li>`. Change:

```css
.ticket-list a, .priority-list > li > a, .priorities-list a, .reports-list a {
```

to:

```css
.ticket-list a, .priority-list .priority-row-body > a, .priorities-list a, .reports-list a {
```

and change:

```css
.ticket-list a:active, .priority-list > li > a:active, .priorities-list a:active, .reports-list a:active { background: var(--color-surface-2); }
```

to:

```css
.ticket-list a:active, .priority-list .priority-row-body > a:active, .priorities-list a:active, .reports-list a:active { background: var(--color-surface-2); }
```

- [ ] **Step 7: Verify the full suite, lint, format, and build**

Run: `just test ./web/...` — Expected: PASS (all priority render/sort tests green).
Run: `just format` then `just lint` — Expected: no new issues.
Run: `just build` — Expected: builds cleanly (embeds the updated templates/static assets).

Note: `drag.js` and `style.css` have no Go unit tests (consistent with the rest of the repo — the existing drag behavior on `.ticket-list` is likewise not unit-tested). Their contract is pinned by the render test (markup) plus the unchanged, already-working `/tickets/reorder` + `SetTicketOrders` path. Optional manual check: `just dev`, open `/priorities/2` with 2+ tickets, drag a row by the ⠿ handle, reload, and confirm the new order persists.

- [ ] **Step 8: Commit**

```bash
git add web/templates/priority_page.html web/static/drag.js web/static/style.css web/handlers_priorities_partial_internal_test.go
git commit -m "feat(web): drag-reorder tickets on the priority page

Give priority rows a drag handle + data-id (wrapped in .priority-row-body so
the breadcrumb/link layout survives), initialize SortableJS on .priority-list,
and add the matching CSS. Drops POST to the existing /tickets/reorder endpoint.

🤖 Generated with [Claude Code](https://claude.com/claude-code)

Co-Authored-By: Claude Code <noreply@anthropic.com>"
```

---

## Self-Review

**Spec coverage:**
- Spec §1 (honor `order` in sort) → Task 1.
- Spec §2 (drag.js selector) → Task 2, Step 5.
- Spec §3 (draggable row markup) → Task 2, Steps 3-4.
- Spec §4 (CSS) → Task 2, Step 6.
- Spec "Testing" (render test + sort unit test) → Task 2 Step 1 + Task 1 Step 1.
- Spec "Data flow" / "Error handling" — satisfied by the reused, unchanged endpoint; no task needed.

**Placeholder scan:** none — every code/step block is concrete.

**Type consistency:** `sortPriorityRowsByOrder([]priorityRow)` and `compareNilLastFloat(*float64, *float64) int` are named identically in Task 1's interface block, test, and implementation. `Ticket.Order` is `*float64` (confirmed in `internal/tickets/ticket.go`), matching `compareNilLastFloat`. The template contract (`data-id`, `.drag-handle`, `.priority-row-body`) is identical across the test (Step 1), template (Step 3), drag.js (Step 5), and CSS (Step 6).
