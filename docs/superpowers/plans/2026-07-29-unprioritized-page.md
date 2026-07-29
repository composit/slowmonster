# Unprioritized Tickets Page Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add a web page at `/priority/unprioritized` listing all open tickets with no effective priority, plus an "Unprioritized (N)" entry on the priorities index.

**Architecture:** Mirrors the existing `/priority/{n}` machinery in `web/handlers_priorities.go`: a new pure filter helper (`unprioritizedTickets`, the complement of `matchingPriorityTickets`), a new handler reusing `buildPriorityRows`/`sortPriorityRows`/breadcrumbs, and a new template trio (partial / full page / HTMX swap) copied from `priority_page.html`. "Unprioritized" is defined by `tickets.EffectivePriority` returning `has == false`.

**Tech Stack:** Go 1.26, `html/template`, Go 1.22 `http.ServeMux` patterns, HTMX. Test/lint via `just test` and `just lint` (golangci-lint + nilaway). Spec: `docs/superpowers/specs/2026-07-29-unprioritized-page-design.md`.

**Worktree:** `/home/matt/repos/slowmonster/trees/unprioritized-page` (branch `unprioritized-page`). All paths below are relative to it. Run all commands from this directory.

---

### Task 1: `unprioritizedTickets` filter helper

**Files:**
- Modify: `web/handlers_priorities.go` (add function after `matchingPriorityTickets`, ~line 115)
- Test: `web/handlers_priorities_internal_test.go` (append)

- [ ] **Step 1: Write the failing test**

Append to `web/handlers_priorities_internal_test.go` (imports `testing`, `time`, `github.com/google/uuid`, and `git.sr.ht/~mr_mattr/slowmonster/internal/tickets` are already present):

```go
func TestUnprioritizedTickets(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 5, 5, 12, 0, 0, 0, time.UTC)

	int64p := func(n int64) *int64 { return &n }
	soon := now.Add(2 * 24 * time.Hour)
	farFuture := now.Add(30 * 24 * time.Hour)
	past := now.Add(-time.Hour)
	future := now.Add(time.Hour)

	noSignals := tickets.Ticket{ID: uuid.New()}
	farDue := tickets.Ticket{ID: uuid.New(), DueDate: &farFuture}
	futureStart := tickets.Ticket{ID: uuid.New(), StartTime: &future}

	tix := []tickets.Ticket{
		{ID: uuid.New(), Priority: int64p(1)}, // explicit P1, excluded
		{ID: uuid.New(), DueDate: &soon},      // implicit P1, excluded
		{ID: uuid.New(), StartTime: &past},    // implicit P2, excluded
		{ID: uuid.New(), Priority: int64p(7)}, // explicit P7, excluded
		noSignals,
		farDue,
		futureStart,
	}

	got := unprioritizedTickets(tix, now)

	want := []uuid.UUID{noSignals.ID, farDue.ID, futureStart.ID}

	if len(got) != len(want) {
		t.Fatalf("got %d tickets, want %d", len(got), len(want))
	}

	for i, id := range want {
		if got[i].ID != id {
			t.Errorf("position %d: got %s, want %s", i, got[i].ID, id)
		}
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `just test -run TestUnprioritizedTickets ./web/...`
Expected: FAIL to compile with `undefined: unprioritizedTickets`

- [ ] **Step 3: Write the implementation**

In `web/handlers_priorities.go`, add directly after `matchingPriorityTickets` (after ~line 115):

```go
// unprioritizedTickets returns the open tickets with no effective priority —
// the complement of matchingPriorityTickets across all levels.
func unprioritizedTickets(open []tickets.Ticket, now time.Time) []tickets.Ticket {
	oneWeek := now.Add(7 * 24 * time.Hour)

	matches := make([]tickets.Ticket, 0)

	for i := range open {
		if _, has := tickets.EffectivePriority(&open[i], now, oneWeek); !has {
			matches = append(matches, open[i])
		}
	}

	return matches
}
```

- [ ] **Step 4: Run test to verify it passes**

Run: `just test -run TestUnprioritizedTickets ./web/...`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add web/handlers_priorities.go web/handlers_priorities_internal_test.go
git commit -m "feat(web): add unprioritizedTickets filter helper"
```

---

### Task 2: Unprioritized page templates

**Files:**
- Create: `web/templates/unprioritized_page.html`
- Test: `web/handlers_priorities_partial_internal_test.go` (append)

Follows the exact structure of `web/templates/priority_page.html` (partial + full page + `_swap` define). The row markup drops the `{{if .Ticket.Priority}}` badge branch — unprioritized tickets never have one.

- [ ] **Step 1: Write the failing tests**

Append to `web/handlers_priorities_partial_internal_test.go` (imports `net/http`, `net/http/httptest`, `strings`, `testing`, `time` are already present; `navMarker` is defined in `handlers_reports_internal_test.go`, `newTestHandlers` in `recover_internal_test.go`):

```go
// TestUnprioritizedPartial_OmitsNavHeader guards the doubled-header bug: the
// htmx fragment must contain only the page content, never the site header.
func TestUnprioritizedPartial_OmitsNavHeader(t *testing.T) {
	t.Parallel()

	h := newTestHandlers(t, time.Now)

	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/priority/unprioritized", http.NoBody)
	w := httptest.NewRecorder()

	h.render(w, r, "unprioritized_partial.html", pageData{Title: "Unprioritized"})

	body := w.Body.String()
	if strings.Contains(body, navMarker) {
		t.Fatalf("partial unexpectedly contains nav header; got %q", body)
	}

	if !strings.Contains(body, "Unprioritized") {
		t.Fatalf("partial missing heading; got %q", body)
	}

	if !strings.Contains(body, "No unprioritized tickets.") {
		t.Fatalf("partial missing empty state; got %q", body)
	}
}

// TestUnprioritizedPage_SingleNavHeader ensures the full page renders the
// header exactly once.
func TestUnprioritizedPage_SingleNavHeader(t *testing.T) {
	t.Parallel()

	h := newTestHandlers(t, time.Now)

	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/priority/unprioritized", http.NoBody)
	w := httptest.NewRecorder()

	h.render(w, r, "unprioritized_page.html", pageData{Title: "Unprioritized"})

	body := w.Body.String()
	if n := strings.Count(body, navMarker); n != 1 {
		t.Fatalf("nav header count=%d want 1; got %q", n, body)
	}
}
```

Append to `web/handlers_priorities_internal_test.go` (this one exercises row rendering and needs `net/http`, `net/http/httptest`, `strings` added to its imports):

```go
func TestUnprioritizedPartial_RendersRowsWithBreadcrumbs(t *testing.T) {
	t.Parallel()

	h := newTestHandlers(t, time.Now)

	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/priority/unprioritized", http.NoBody)
	w := httptest.NewRecorder()

	parent := tickets.Ticket{ID: uuid.New(), Description: "parent ticket"}
	child := tickets.Ticket{ID: uuid.New(), Description: "child ticket"}

	h.render(w, r, "unprioritized_partial.html", pageData{
		Title: "Unprioritized",
		PriorityRows: []priorityRow{
			{Ticket: child, Ancestors: []tickets.Ticket{parent}},
		},
	})

	body := w.Body.String()

	for _, want := range []string{"child ticket", "parent ticket", "/tickets/" + child.ID.String()} {
		if !strings.Contains(body, want) {
			t.Errorf("partial missing %q; got %q", want, body)
		}
	}

	if strings.Contains(body, "No unprioritized tickets.") {
		t.Errorf("empty state rendered despite rows; got %q", body)
	}
}

func TestUnprioritizedSwap_IncludesOOBTitle(t *testing.T) {
	t.Parallel()

	h := newTestHandlers(t, time.Now)

	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/priority/unprioritized", http.NoBody)
	w := httptest.NewRecorder()

	h.render(w, r, "unprioritized_swap", pageData{Title: "Unprioritized"})

	body := w.Body.String()
	if !strings.Contains(body, `hx-swap-oob="true"`) {
		t.Fatalf("swap missing oob title; got %q", body)
	}
}
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `just test -run 'TestUnprioritized(Partial|Page|Swap)' ./web/...`
Expected: FAIL — `h.render` errors because the templates are undefined (the assertions on body content fail)

- [ ] **Step 3: Create the template**

Create `web/templates/unprioritized_page.html`:

```html
{{define "unprioritized_partial.html"}}
<div class="page-header">
  <h1 class="page-title-desktop">Unprioritized</h1>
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
      {{if .Ticket.DueDate}}<span class="badge due">Due {{formatDate .Ticket.DueDate}}</span>{{end}}
    </a>
  </li>
  {{end}}
</ul>
{{else}}
<p class="empty">No unprioritized tickets.</p>
{{end}}
{{end}}

{{define "unprioritized_page.html"}}
<!DOCTYPE html>
<html lang="en">
<head>
  {{template "head" .}}
  <title>Unprioritized - slowmonster</title>
</head>
<body>
  {{template "nav" .}}
  <main>
    {{template "running_banner" .}}
    {{template "unprioritized_partial.html" .}}
  </main>
  {{template "footer" .}}
</body>
</html>
{{end}}

{{define "unprioritized_swap"}}{{template "oob_title" .}}{{template "unprioritized_partial.html" .}}{{end}}
```

- [ ] **Step 4: Run tests to verify they pass**

Run: `just test -run 'TestUnprioritized(Partial|Page|Swap)' ./web/...`
Expected: PASS (4 tests)

- [ ] **Step 5: Commit**

```bash
git add web/templates/unprioritized_page.html web/handlers_priorities_partial_internal_test.go web/handlers_priorities_internal_test.go
git commit -m "feat(web): add unprioritized page templates"
```

---

### Task 3: Handler and route

**Files:**
- Modify: `web/handlers_priorities.go` (add handler after `priorityPage`, ~line 98)
- Modify: `web/server.go` (route registration, ~line 183)

No new unit test: the handler hits `database.Pool` via `tickets.GetTicketsByUserID`, and this codebase tests such handlers through their pure helpers (Task 1) and template rendering (Task 2), not with a DB fake. Verification here is compile + full suite + lint.

- [ ] **Step 1: Add the handler**

In `web/handlers_priorities.go`, add directly after `priorityPage` (after ~line 98):

```go
// unprioritizedPage renders a flat list of all open tickets with no effective
// priority.
func (h *handlers) unprioritizedPage(w http.ResponseWriter, r *http.Request) {
	userID := userIDFromRequest(r)

	all, err := tickets.GetTicketsByUserID(r.Context(), userID)
	if err != nil {
		h.serverError(w, "loading tickets", err)

		return
	}

	matches := unprioritizedTickets(filterOpen(all), time.Now())

	ids := make([]uuid.UUID, 0, len(matches))
	for i := range matches {
		ids = append(ids, matches[i].ID)
	}

	ancestorsByID, err := tickets.GetAncestorsForMany(r.Context(), userID, ids)
	if err != nil {
		h.serverError(w, "loading breadcrumb ancestors", err)

		return
	}

	rows := buildPriorityRows(matches, ancestorsByID)
	sortPriorityRows(rows)

	data := pageData{
		Title:        "Unprioritized",
		ActiveNav:    "priorities",
		PriorityRows: rows,
	}

	if isHTMX(r) {
		h.render(w, r, "unprioritized_swap", data)

		return
	}

	h.render(w, r, "unprioritized_page.html", data)
}
```

- [ ] **Step 2: Register the route**

In `web/server.go`, between the existing lines 183 and 184:

```go
	mux.Handle("GET /priority", h.requireAuth(http.HandlerFunc(h.prioritiesIndex)))
	mux.Handle("GET /priority/unprioritized", h.requireAuth(http.HandlerFunc(h.unprioritizedPage)))
	mux.Handle("GET /priority/{n}", h.requireAuth(http.HandlerFunc(h.priorityPage)))
```

(The literal segment `unprioritized` takes precedence over the `{n}` wildcard under ServeMux precedence rules, so `priorityPage` is unaffected; `priorityPage` would 404 it anyway since it only accepts integers.)

- [ ] **Step 3: Verify build and full web test suite**

Run: `just test ./web/...`
Expected: PASS, no compile errors

- [ ] **Step 4: Commit**

```bash
git add web/handlers_priorities.go web/server.go
git commit -m "feat(web): serve unprioritized tickets at /priority/unprioritized"
```

---

### Task 4: "Unprioritized (N)" entry on the priorities index

**Files:**
- Modify: `web/handlers.go` (`pageData` struct, ~line 81)
- Modify: `web/handlers_priorities.go` (`prioritiesIndex`, lines 29–47)
- Modify: `web/templates/priorities_list_page.html`
- Test: `web/handlers_priorities_partial_internal_test.go` (append)

- [ ] **Step 1: Write the failing test**

Append to `web/handlers_priorities_partial_internal_test.go`:

```go
// TestPrioritiesListPage_UnprioritizedLink verifies the index links to the
// unprioritized page when the count is positive and omits it when zero.
func TestPrioritiesListPage_UnprioritizedLink(t *testing.T) {
	t.Parallel()

	h := newTestHandlers(t, time.Now)

	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/priority", http.NoBody)
	w := httptest.NewRecorder()

	h.render(w, r, "priorities_list_page.html", pageData{
		Title:              "Priorities",
		UnprioritizedCount: 3,
	})

	body := w.Body.String()
	if !strings.Contains(body, `href="/priority/unprioritized"`) {
		t.Fatalf("index missing unprioritized link; got %q", body)
	}

	if !strings.Contains(body, "(3)") {
		t.Fatalf("index missing unprioritized count; got %q", body)
	}

	w = httptest.NewRecorder()

	h.render(w, r, "priorities_list_page.html", pageData{Title: "Priorities"})

	if strings.Contains(w.Body.String(), "/priority/unprioritized") {
		t.Fatalf("index shows unprioritized link with zero count; got %q", w.Body.String())
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `just test -run TestPrioritiesListPage_UnprioritizedLink ./web/...`
Expected: FAIL to compile with `unknown field UnprioritizedCount in struct literal`

- [ ] **Step 3: Add the `pageData` field**

In `web/handlers.go`, in the `pageData` struct, immediately after the `ChildCount int` field (~line 81):

```go
	ChildCount        int
	UnprioritizedCount int
```

Then run `just format` so gofumpt realigns the struct field comments/columns if needed.

- [ ] **Step 4: Populate the count in `prioritiesIndex`**

In `web/handlers_priorities.go`, replace the body of `prioritiesIndex` (lines 29–47) so the same `now` feeds both computations:

```go
func (h *handlers) prioritiesIndex(w http.ResponseWriter, r *http.Request) {
	userID := userIDFromRequest(r)

	all, err := tickets.GetTicketsByUserID(r.Context(), userID)
	if err != nil {
		h.serverError(w, "loading tickets", err)

		return
	}

	now := time.Now()
	open := filterOpen(all)
	levels := bucketByPriority(open, now)

	h.render(w, r, "priorities_list_page.html", pageData{
		Title:              "Priorities",
		ActiveNav:          "priorities",
		PriorityLevels:     levels,
		UnprioritizedCount: len(unprioritizedTickets(open, now)),
	})
}
```

- [ ] **Step 5: Add the link to the template**

In `web/templates/priorities_list_page.html`, insert between the existing `{{end}}` (closing the `{{if .PriorityLevels}}` block, line 26) and `</main>` (line 27):

```html
    {{if .UnprioritizedCount}}
    <ul class="priorities-list">
      <li>
        <a href="/priority/unprioritized" hx-get="/priority/unprioritized" hx-target="main" hx-push-url="true">Unprioritized</a>
        <span class="muted">({{.UnprioritizedCount}})</span>
      </li>
    </ul>
    {{end}}
```

The existing "No prioritized tickets." empty state still keys off `.PriorityLevels` only, per the spec.

- [ ] **Step 6: Run test to verify it passes**

Run: `just test -run TestPrioritiesListPage_UnprioritizedLink ./web/...`
Expected: PASS

- [ ] **Step 7: Commit**

```bash
git add web/handlers.go web/handlers_priorities.go web/templates/priorities_list_page.html web/handlers_priorities_partial_internal_test.go
git commit -m "feat(web): link unprioritized tickets from priorities index"
```

---

### Task 5: Full verification

**Files:** none new.

- [ ] **Step 1: Format**

Run: `just format`
Expected: no diff, or formatting-only changes (if changes, amend them into the last commit with `git add -u && git commit --amend --no-edit`)

- [ ] **Step 2: Full test suite**

Run: `just test`
Expected: all packages PASS

- [ ] **Step 3: Lint**

Run: `just lint`
Expected: no findings from golangci-lint or nilaway

- [ ] **Step 4: Commit any stragglers**

Only if format/lint required fixes not yet committed:

```bash
git add -u
git commit -m "chore(web): format and lint fixes for unprioritized page"
```
