# Edit Ticket Times and Amounts Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add full CRUD for time and amount records on the `/tickets/{id}/edit` web screen via per-row HTMX, including manual creation of times (with arbitrary start/end) and amounts (with arbitrary value/timestamp).

**Architecture:** Two new sections appear on the edit ticket form. Each row is independently saved/deleted via dedicated HTMX endpoints (`POST /times/{id}`, `DELETE /times/{id}`, etc.). Six new web handlers wrap the existing `internal/tickets` CRUD functions; no changes to the `tickets` package, no schema changes. Per-ticket creation uses `POST /tickets/{id}/times` and `POST /tickets/{id}/amounts`, which verify ticket ownership via `GetTicketByID` before insert.

**Tech Stack:** Go 1.22+ `net/http` mux, html/template, htmx, postgres via pgx/v5.

**Spec:** `docs/superpowers/specs/2026-04-28-edit-times-and-amounts-design.md`

**Deferred scope:** No handler-test framework exists in the `web` package. The recurring-tickets plan (2026-04-23) made the same deferral. For this feature: a unit test for `parseFormFloat` (pure function, fits the tickets package test pattern), and manual verification against the dev DB in Task 7. Adding a handler test harness is a separate plan.

**Commit signing note:** This repo enforces GPG-signed commits via `git -c include.path=$HOME/.config/codetyper/gitconfig commit ...`. Every `git commit` step below uses this form. If pinentry times out, the user must unlock GPG and rerun the commit; do not amend.

---

## File Structure

| File | Action | Responsibility |
|------|--------|----------------|
| `web/handlers.go` | Modify | Add `parseFormFloat`. Add 6 handlers: `createTime`, `updateTime`, `deleteTime`, `createAmount`, `updateAmount`, `deleteAmount`. Extend `editTicketForm` to load times+amounts and pass them in `pageData`. Extend `pageData` with `Times []tickets.Time` and `Amounts []tickets.Amount`. |
| `web/handlers_test.go` | Create | Unit tests for `parseFormFloat`. |
| `web/server.go` | Modify | Register 6 new routes. |
| `web/templates/ticket_form.html` | Modify | Add Times and Amounts sections below the recurrence row, above form-actions. |
| `web/templates/time_row.html` | Create | One editable time row partial: `started_at`/`ended_at` inputs + Save/Delete buttons. |
| `web/templates/amount_row.html` | Create | One editable amount row partial: `amount`/`amounted_at` inputs + Save/Delete buttons. |
| `web/static/style.css` | Modify | Styles for the new `.row-list`, `.row`, and section headings. |

---

## Task 1: parseFormFloat helper

**Files:**
- Modify: `web/handlers.go` (add helper near `parseFormDateTime`)
- Create: `web/handlers_test.go`

- [ ] **Step 1: Write the failing test**

Create `web/handlers_test.go`:

```go
package web

import (
	"math"
	"testing"
)

func TestParseFormFloat(t *testing.T) {
	tests := []struct {
		name    string
		in      string
		want    float64
		wantOK  bool
	}{
		{"empty string returns zero ok=false", "", 0, false},
		{"valid integer", "42", 42, true},
		{"valid decimal", "3.14", 3.14, true},
		{"valid negative", "-7.5", -7.5, true},
		{"valid zero", "0", 0, true},
		{"invalid garbage", "abc", 0, false},
		{"invalid mixed", "12abc", 0, false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := parseFormFloat(tc.in)
			if ok != tc.wantOK {
				t.Fatalf("ok = %v, want %v", ok, tc.wantOK)
			}

			if math.Abs(got-tc.want) > 1e-9 {
				t.Fatalf("got = %v, want %v", got, tc.want)
			}
		})
	}
}
```

- [ ] **Step 2: Run the test to verify it fails**

Run: `cd /home/matt/codes/src/sr.ht/mr_mattr/slowmonster && go test ./web/... -run TestParseFormFloat`
Expected: FAIL with "undefined: parseFormFloat".

- [ ] **Step 3: Implement parseFormFloat**

Add to `web/handlers.go` near `parseFormDateTime` (around line 515):

```go
// parseFormFloat parses a numeric form value into a float64.
// Returns (0, false) for empty input or unparseable values; (n, true) otherwise.
func parseFormFloat(s string) (float64, bool) {
	if s == "" {
		return 0, false
	}

	var n float64
	if _, err := fmt.Sscanf(s, "%f", &n); err != nil {
		return 0, false
	}

	// Sscanf is lenient — "12abc" parses as 12. Reject trailing garbage by
	// requiring the format to consume the entire input.
	var trailing string
	if _, err := fmt.Sscanf(s, "%f%s", &n, &trailing); err == nil {
		return 0, false
	}

	return n, true
}
```

- [ ] **Step 4: Run the test to verify it passes**

Run: `cd /home/matt/codes/src/sr.ht/mr_mattr/slowmonster && go test ./web/... -run TestParseFormFloat -v`
Expected: PASS, all subtests green.

- [ ] **Step 5: Commit**

```bash
git add web/handlers.go web/handlers_test.go
git -c include.path=$HOME/.config/codetyper/gitconfig commit -m "add parseFormFloat helper for amount form input"
```

---

## Task 2: Load times and amounts in editTicketForm

**Files:**
- Modify: `web/handlers.go` (extend `pageData` and `editTicketForm`)

This task adds the data plumbing. UI for displaying these rows comes in Tasks 4 and 6.

- [ ] **Step 1: Extend pageData**

In `web/handlers.go`, modify the `pageData` struct (around line 25) to add two fields:

```go
type pageData struct {
	Title       string
	Ticket      *tickets.Ticket
	Tickets     []tickets.Ticket
	Times       []tickets.Time
	Amounts     []tickets.Amount
	Breadcrumbs []tickets.Ticket
	ParentID    string
	RunningTime *tickets.Time
	Error       string
}
```

- [ ] **Step 2: Add a sort import**

In `web/handlers.go`, add `"sort"` to the import block.

- [ ] **Step 3: Modify editTicketForm to load times and amounts**

Replace the body of `editTicketForm` (around lines 209-225) with:

```go
func (h *handlers) editTicketForm(w http.ResponseWriter, r *http.Request) {
	userID := userIDFromRequest(r)

	ticketID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		http.NotFound(w, r)
		return
	}

	ticket, err := tickets.GetTicketByID(r.Context(), userID, ticketID)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	times, err := tickets.GetTimesByUserID(r.Context(), userID, &tickets.TimeQuery{
		TicketIDs: []uuid.UUID{ticketID},
	})
	if err != nil {
		h.serverError(w, "loading times", err)
		return
	}

	sort.Slice(times, func(i, j int) bool {
		return startedAtOrZero(&times[i]).After(startedAtOrZero(&times[j]))
	})

	amounts, err := tickets.GetAmountsByUserID(r.Context(), userID, &tickets.AmountQuery{
		TicketIDs: []uuid.UUID{ticketID},
	})
	if err != nil {
		h.serverError(w, "loading amounts", err)
		return
	}

	sort.Slice(amounts, func(i, j int) bool {
		return amountedAtOrZero(&amounts[i]).After(amountedAtOrZero(&amounts[j]))
	})

	h.render(w, "ticket_form.html", pageData{
		Title:   "Edit Ticket",
		Ticket:  ticket,
		Times:   times,
		Amounts: amounts,
	})
}
```

- [ ] **Step 4: Add the sort key helpers**

Append to `web/handlers.go` (above `filterOpen` at the bottom):

```go
// startedAtOrZero returns t.StartedAt or the zero time if nil. Used for
// sorting time records by start (newest first), where a nil started_at sinks
// to the bottom.
func startedAtOrZero(t *tickets.Time) time.Time {
	if t.StartedAt == nil {
		return time.Time{}
	}

	return *t.StartedAt
}

// amountedAtOrZero returns a.AmountedAt or the zero time if nil.
func amountedAtOrZero(a *tickets.Amount) time.Time {
	if a.AmountedAt == nil {
		return time.Time{}
	}

	return *a.AmountedAt
}
```

- [ ] **Step 5: Verify the build**

Run: `cd /home/matt/codes/src/sr.ht/mr_mattr/slowmonster && go build ./...`
Expected: build succeeds.

- [ ] **Step 6: Run existing tests to confirm no regression**

Run: `cd /home/matt/codes/src/sr.ht/mr_mattr/slowmonster && go test ./...`
Expected: all PASS.

- [ ] **Step 7: Commit**

```bash
git add web/handlers.go
git -c include.path=$HOME/.config/codetyper/gitconfig commit -m "load times and amounts in editTicketForm"
```

---

## Task 3: Time row partial template

**Files:**
- Create: `web/templates/time_row.html`

This template renders one editable time row. It is included by `ticket_form.html` (Task 4) and re-rendered by `createTime`/`updateTime` after each HTMX call.

- [ ] **Step 1: Create the template**

Create `web/templates/time_row.html`:

```html
{{define "time_row.html"}}
<div class="row time-row" id="time-{{.Time.ID}}">
  <input type="datetime-local" name="started_at"
    value="{{formatDateTimeInput .Time.StartedAt}}"
    aria-label="Start">
  <input type="datetime-local" name="ended_at"
    value="{{formatDateTimeInput .Time.EndedAt}}"
    aria-label="End (blank = running)">
  <button type="button" class="button small"
    hx-post="/times/{{.Time.ID}}"
    hx-include="closest .row"
    hx-target="#time-{{.Time.ID}}"
    hx-swap="outerHTML">
    Save
  </button>
  <button type="button" class="button danger small"
    hx-delete="/times/{{.Time.ID}}"
    hx-target="#time-{{.Time.ID}}"
    hx-swap="outerHTML">
    Delete
  </button>
</div>
{{end}}
```

The wrapper `id="time-{{.Time.ID}}"` is the HTMX swap target. `hx-include="closest .row"` makes Save POST both inputs from the same row. The Delete handler returns an empty body, and `hx-swap="outerHTML"` then removes the row entirely.

The template expects `.Time` (a `*tickets.Time`) in scope.

- [ ] **Step 2: Verify the template parses**

Run: `cd /home/matt/codes/src/sr.ht/mr_mattr/slowmonster && go build ./web/...`
Expected: build succeeds. (The template is loaded via the `embed.FS` glob; a parse error would surface at server startup, not build time, but build at least confirms no embed-side issue.)

- [ ] **Step 3: Commit**

```bash
git add web/templates/time_row.html
git -c include.path=$HOME/.config/codetyper/gitconfig commit -m "add time_row.html partial"
```

---

## Task 4: Time CRUD handlers, routes, and Times section in ticket_form.html

**Files:**
- Modify: `web/handlers.go` (3 new handlers)
- Modify: `web/server.go` (3 new routes)
- Modify: `web/templates/ticket_form.html` (add Times section)

- [ ] **Step 1: Add the createTime handler**

Append to `web/handlers.go`:

```go
// createTime adds a new time record to the ticket. Defaults: started_at = now,
// ended_at = nil (running). The new row is returned as HTML for HTMX to swap in.
func (h *handlers) createTime(w http.ResponseWriter, r *http.Request) {
	userID := userIDFromRequest(r)

	ticketID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		http.NotFound(w, r)
		return
	}

	if _, err := tickets.GetTicketByID(r.Context(), userID, ticketID); err != nil {
		http.NotFound(w, r)
		return
	}

	now := time.Now()
	timeRecord := &tickets.Time{
		TicketID:  ticketID,
		StartedAt: &now,
	}

	created, err := tickets.CreateTime(r.Context(), userID, timeRecord)
	if err != nil {
		h.serverError(w, "creating time", err)
		return
	}

	h.render(w, "time_row.html", pageData{Time: created})
}
```

- [ ] **Step 2: Add the updateTime handler**

Append to `web/handlers.go`:

```go
// updateTime saves changes to started_at and ended_at on a time record.
// Returns the updated row HTML.
func (h *handlers) updateTime(w http.ResponseWriter, r *http.Request) {
	userID := userIDFromRequest(r)

	timeID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		http.NotFound(w, r)
		return
	}

	startedAt := parseFormDateTime(r.FormValue("started_at"))
	if startedAt == nil {
		http.Error(w, "started_at is required", http.StatusBadRequest)
		return
	}

	endedAt := parseFormDateTime(r.FormValue("ended_at"))
	if endedAt != nil && !endedAt.After(*startedAt) {
		http.Error(w, "ended_at must be after started_at", http.StatusBadRequest)
		return
	}

	updated, err := tickets.UpdateTime(r.Context(), userID, &tickets.Time{
		ID:        timeID,
		StartedAt: startedAt,
		EndedAt:   endedAt,
	})
	if err != nil {
		h.serverError(w, "updating time", err)
		return
	}

	h.render(w, "time_row.html", pageData{Time: updated})
}
```

Note on `mergeTime` semantics: `internal/tickets/time.go`'s `mergeTime` only overwrites `EndedAt` when the updated value is non-nil — meaning the form cannot clear `ended_at` to "restart" a stopped timer. That matches the design intent ("clearing ended_at to restart" was explicitly out of scope). If the user wants to actually delete and re-create instead, that's available via the Delete button.

- [ ] **Step 3: Add the deleteTime handler**

Append to `web/handlers.go`:

```go
// deleteTime removes a time record. Responds 204; HTMX swaps the row out.
func (h *handlers) deleteTime(w http.ResponseWriter, r *http.Request) {
	userID := userIDFromRequest(r)

	timeID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		http.NotFound(w, r)
		return
	}

	if _, err := tickets.DeleteTime(r.Context(), userID, &tickets.Time{ID: timeID}); err != nil {
		h.serverError(w, "deleting time", err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}
```

- [ ] **Step 4: Extend pageData with a Time field**

In `web/handlers.go`, modify `pageData` to add a single-time field used by row partials:

```go
type pageData struct {
	Title       string
	Ticket      *tickets.Ticket
	Tickets     []tickets.Ticket
	Times       []tickets.Time
	Amounts     []tickets.Amount
	Time        *tickets.Time
	Amount      *tickets.Amount
	Breadcrumbs []tickets.Ticket
	ParentID    string
	RunningTime *tickets.Time
	Error       string
}
```

(Adding `Amount` here at the same time even though it's used in Task 7 — both row partials need a single-record field, and grouping the struct change keeps churn tidy.)

- [ ] **Step 5: Register the routes**

In `web/server.go`, add inside the route registration block (after the existing ticket routes, before `loggedMux := requestLogger(mux)`):

```go
	mux.Handle("POST /tickets/{id}/times", h.requireAuth(http.HandlerFunc(h.createTime)))
	mux.Handle("POST /times/{id}", h.requireAuth(http.HandlerFunc(h.updateTime)))
	mux.Handle("DELETE /times/{id}", h.requireAuth(http.HandlerFunc(h.deleteTime)))
```

- [ ] **Step 6: Add the Times section to ticket_form.html**

In `web/templates/ticket_form.html`, between the closing `</div>` of `.recurrence-row` (around line 64) and the parent_id hidden input block (around line 66), insert:

```html
      <section class="row-section">
        <h2>Times</h2>
        <button type="button" class="button small"
          hx-post="/tickets/{{.Ticket.ID}}/times"
          hx-target="#times-list"
          hx-swap="afterbegin">
          Add Time
        </button>
        <div id="times-list" class="row-list">
          {{if .Times}}
            {{range .Times}}
              {{template "time_row.html" (dict "Time" .)}}
            {{end}}
          {{else}}
            <p class="row-empty">No times logged.</p>
          {{end}}
        </div>
      </section>
```

The `dict` template helper (already in `web/funcs.go`) wraps each `Time` into the `{Time: ...}` shape that `time_row.html` expects.

Wrap that block with `{{if .Ticket}} ... {{end}}` if it isn't already inside a Ticket-only branch — check the existing form: the Times section should NOT render on the New Ticket screen (no ticket ID yet). So the actual insertion is:

```html
      {{if .Ticket}}
      <section class="row-section">
        <h2>Times</h2>
        <button type="button" class="button small"
          hx-post="/tickets/{{.Ticket.ID}}/times"
          hx-target="#times-list"
          hx-swap="afterbegin">
          Add Time
        </button>
        <div id="times-list" class="row-list">
          {{if .Times}}
            {{range .Times}}
              {{template "time_row.html" (dict "Time" .)}}
            {{end}}
          {{else}}
            <p class="row-empty">No times logged.</p>
          {{end}}
        </div>
      </section>
      {{end}}
```

- [ ] **Step 7: Build and run existing tests**

Run: `cd /home/matt/codes/src/sr.ht/mr_mattr/slowmonster && go build ./... && go test ./...`
Expected: build succeeds; all tests PASS.

- [ ] **Step 8: Manual smoke check**

Start the dev server (whichever command the user normally uses; check `justfile` if needed), open `http://localhost:<port>/tickets/<some-existing-ticket>/edit` in a browser, and verify:

1. The Times section renders below the recurrence row.
2. If the ticket has existing times, they show as editable rows.
3. Clicking "Add Time" creates a new row at the top with `started_at` set to roughly now.
4. Editing `started_at` or `ended_at` and clicking Save persists; reloading the page shows the updated values.
5. Setting `ended_at` to a value before `started_at` returns a 400 (visible in the browser console / network tab).
6. Clicking Delete removes the row, and reloading confirms it's gone from the database.

If any of these fail, fix before committing.

- [ ] **Step 9: Commit**

```bash
git add web/handlers.go web/server.go web/templates/ticket_form.html
git -c include.path=$HOME/.config/codetyper/gitconfig commit -m "add time CRUD on edit ticket screen"
```

---

## Task 5: Amount row partial template

**Files:**
- Create: `web/templates/amount_row.html`

- [ ] **Step 1: Create the template**

Create `web/templates/amount_row.html`:

```html
{{define "amount_row.html"}}
<div class="row amount-row" id="amount-{{.Amount.ID}}">
  <input type="number" name="amount" step="any"
    value="{{.Amount.Amount}}"
    aria-label="Amount">
  <input type="datetime-local" name="amounted_at"
    value="{{formatDateTimeInput .Amount.AmountedAt}}"
    aria-label="When">
  <button type="button" class="button small"
    hx-post="/amounts/{{.Amount.ID}}"
    hx-include="closest .row"
    hx-target="#amount-{{.Amount.ID}}"
    hx-swap="outerHTML">
    Save
  </button>
  <button type="button" class="button danger small"
    hx-delete="/amounts/{{.Amount.ID}}"
    hx-target="#amount-{{.Amount.ID}}"
    hx-swap="outerHTML">
    Delete
  </button>
</div>
{{end}}
```

The template expects `.Amount` (a `*tickets.Amount`) in scope.

- [ ] **Step 2: Verify the build**

Run: `cd /home/matt/codes/src/sr.ht/mr_mattr/slowmonster && go build ./web/...`
Expected: build succeeds.

- [ ] **Step 3: Commit**

```bash
git add web/templates/amount_row.html
git -c include.path=$HOME/.config/codetyper/gitconfig commit -m "add amount_row.html partial"
```

---

## Task 6: Amount CRUD handlers, routes, and Amounts section in ticket_form.html

**Files:**
- Modify: `web/handlers.go` (3 new handlers)
- Modify: `web/server.go` (3 new routes)
- Modify: `web/templates/ticket_form.html` (add Amounts section)

- [ ] **Step 1: Add the createAmount handler**

Append to `web/handlers.go`:

```go
// createAmount adds a new amount record to the ticket. Defaults: amount = 0,
// amounted_at = now. Returns the new row HTML.
func (h *handlers) createAmount(w http.ResponseWriter, r *http.Request) {
	userID := userIDFromRequest(r)

	ticketID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		http.NotFound(w, r)
		return
	}

	if _, err := tickets.GetTicketByID(r.Context(), userID, ticketID); err != nil {
		http.NotFound(w, r)
		return
	}

	now := time.Now()
	amount := &tickets.Amount{
		TicketID:   ticketID,
		Amount:     0,
		AmountedAt: &now,
	}

	created, err := tickets.CreateAmount(r.Context(), userID, amount)
	if err != nil {
		h.serverError(w, "creating amount", err)
		return
	}

	h.render(w, "amount_row.html", pageData{Amount: created})
}
```

- [ ] **Step 2: Add the updateAmount handler**

Append to `web/handlers.go`:

```go
// updateAmount saves changes to amount and amounted_at on an amount record.
// Returns the updated row HTML.
func (h *handlers) updateAmount(w http.ResponseWriter, r *http.Request) {
	userID := userIDFromRequest(r)

	amountID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		http.NotFound(w, r)
		return
	}

	value, ok := parseFormFloat(r.FormValue("amount"))
	if !ok {
		http.Error(w, "amount must be a number", http.StatusBadRequest)
		return
	}

	amountedAt := parseFormDateTime(r.FormValue("amounted_at"))
	if amountedAt == nil {
		http.Error(w, "amounted_at is required", http.StatusBadRequest)
		return
	}

	updated, err := tickets.UpdateAmount(r.Context(), userID, &tickets.Amount{
		ID:         amountID,
		Amount:     value,
		AmountedAt: amountedAt,
	})
	if err != nil {
		h.serverError(w, "updating amount", err)
		return
	}

	h.render(w, "amount_row.html", pageData{Amount: updated})
}
```

- [ ] **Step 3: Add the deleteAmount handler**

Append to `web/handlers.go`:

```go
// deleteAmount removes an amount record. Responds 204; HTMX swaps the row out.
func (h *handlers) deleteAmount(w http.ResponseWriter, r *http.Request) {
	userID := userIDFromRequest(r)

	amountID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		http.NotFound(w, r)
		return
	}

	if _, err := tickets.DeleteAmount(r.Context(), userID, &tickets.Amount{ID: amountID}); err != nil {
		h.serverError(w, "deleting amount", err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}
```

- [ ] **Step 4: Register the routes**

In `web/server.go`, add (immediately after the time routes registered in Task 4):

```go
	mux.Handle("POST /tickets/{id}/amounts", h.requireAuth(http.HandlerFunc(h.createAmount)))
	mux.Handle("POST /amounts/{id}", h.requireAuth(http.HandlerFunc(h.updateAmount)))
	mux.Handle("DELETE /amounts/{id}", h.requireAuth(http.HandlerFunc(h.deleteAmount)))
```

- [ ] **Step 5: Add the Amounts section to ticket_form.html**

In `web/templates/ticket_form.html`, immediately after the Times `</section>` (and inside the same `{{if .Ticket}} ... {{end}}` guard added in Task 4), insert:

```html
      <section class="row-section">
        <h2>Amounts</h2>
        <button type="button" class="button small"
          hx-post="/tickets/{{.Ticket.ID}}/amounts"
          hx-target="#amounts-list"
          hx-swap="afterbegin">
          Add Amount
        </button>
        <div id="amounts-list" class="row-list">
          {{if .Amounts}}
            {{range .Amounts}}
              {{template "amount_row.html" (dict "Amount" .)}}
            {{end}}
          {{else}}
            <p class="row-empty">No amounts logged.</p>
          {{end}}
        </div>
      </section>
```

The simplest layout puts both sections inside one `{{if .Ticket}} ... {{end}}` block. The final shape is:

```html
{{if .Ticket}}
  <section class="row-section">...Times...</section>
  <section class="row-section">...Amounts...</section>
{{end}}
```

- [ ] **Step 6: Build and run existing tests**

Run: `cd /home/matt/codes/src/sr.ht/mr_mattr/slowmonster && go build ./... && go test ./...`
Expected: build succeeds; all tests PASS.

- [ ] **Step 7: Manual smoke check**

Restart the dev server, open the edit screen for an existing ticket, and verify:

1. The Amounts section renders below the Times section.
2. Existing amounts (if any) show as editable rows.
3. "Add Amount" creates a new row at the top with `amount=0` and `amounted_at` set to roughly now.
4. Editing `amount` and `amounted_at` and clicking Save persists; reloading the page shows the updated values.
5. Submitting `amount=abc` returns 400 (browser console / network tab).
6. Submitting empty `amounted_at` returns 400.
7. Clicking Delete removes the row.

- [ ] **Step 8: Commit**

```bash
git add web/handlers.go web/server.go web/templates/ticket_form.html
git -c include.path=$HOME/.config/codetyper/gitconfig commit -m "add amount CRUD on edit ticket screen"
```

---

## Task 7: CSS polish and final verification

**Files:**
- Modify: `web/static/style.css` (new selectors only — append at the end of the file)

- [ ] **Step 1: Add the CSS**

Append to `web/static/style.css`:

```css
/* Times and Amounts sections on edit ticket */
.row-section {
  margin-top: 2rem;
}

.row-section h2 {
  font-size: 1rem;
  font-weight: 600;
  margin-bottom: 0.5rem;
}

.row-list {
  margin-top: 0.75rem;
  display: flex;
  flex-direction: column;
  gap: 0.5rem;
}

.row {
  display: flex;
  flex-wrap: wrap;
  gap: 0.5rem;
  align-items: center;
  padding: 0.5rem;
  border: 1px solid var(--color-border);
  border-radius: var(--radius);
  background: var(--color-surface);
}

.row input[type="datetime-local"],
.row input[type="number"] {
  padding: 0.35rem;
  border: 1px solid var(--color-border);
  border-radius: var(--radius);
  font: inherit;
  font-size: 0.9rem;
  background: var(--color-bg, var(--color-surface));
  color: var(--color-text);
}

.row-empty {
  color: var(--color-muted);
  font-size: 0.875rem;
  margin: 0.5rem 0 0;
}
```

These selectors use existing CSS variables already defined in `style.css`. If `--color-bg` is not defined, the `var(... , var(--color-surface))` fallback keeps things working.

- [ ] **Step 2: Final manual end-to-end verification**

Restart the dev server. On `/tickets/<some-existing-ticket>/edit`, walk through the full design's verification checklist (from the spec, "Testing" section):

1. Add a time on the edit screen, set start and end, Save. Verify it persists across reload.
2. Edit an existing time's start; verify Save persists and the row updates without a full page reload.
3. Delete a time; verify the row disappears and the record is gone after reload.
4. Repeat steps 1-3 for amounts.
5. Verify that a currently-running timer (created via the detail-page Start button) appears in the Times list with empty `ended_at`. Set its `ended_at` via the edit screen and Save. Verify the running timer disappears from the detail page's `timer_controls`.
6. Verify `ended_at <= started_at` produces a 400 error (visible in network tab) and does not persist (reload to confirm).
7. Verify `amount` field rejects `"abc"` with 400.
8. Verify the New Ticket screen (`/tickets/new`) does NOT show the Times/Amounts sections (they're inside the `{{if .Ticket}}` guard).

Also verify the section styles look consistent with the rest of the form (rows are visually distinct, buttons aligned, no obvious layout breaks at narrow widths).

If anything fails: fix in place. The spec's risks and mitigations explicitly accept "last write wins" for concurrent edits and "no delete confirmation" — those are not defects.

- [ ] **Step 3: Commit**

```bash
git add web/static/style.css
git -c include.path=$HOME/.config/codetyper/gitconfig commit -m "style time and amount rows on edit ticket"
```

---

## Self-review checklist (recorded; ran before this plan was committed)

- **Spec coverage:** All design sections map to tasks. Routes ↔ Task 4 + Task 6. Defaults on create ↔ Tasks 4/6 step 1. Validation ↔ Task 4 step 2 (time), Task 6 step 2 (amount). Authorization ↔ ticket-id verify in createTime/createAmount, user-id filter inside `Update*`/`Delete*`. Data loading ↔ Task 2. Time zones ↔ uses existing `parseFormDateTime` (no change). UI layout (rows + buttons + empty state) ↔ Tasks 3/4/5/6. Out-of-scope items (description editing, detail-page display, bulk ops, stop-from-edit button) are not scheduled.
- **Placeholder scan:** No "TBD"/"TODO"; every code step has full code; every command has expected output.
- **Type consistency:** `pageData.Time` and `pageData.Amount` (singular) used by row partials, defined once in Task 4 step 4. Handler signatures and uuid path-value extraction match the existing pattern in `handlers.go`. Template names (`time_row.html`, `amount_row.html`) match between create-task and consume-task.
