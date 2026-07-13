# Clear Date Fields Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add a "Clear" button next to the Start Time and Due Date inputs in the ticket edit form so users can empty a `datetime-local` input and clear the date on save.

**Architecture:** Pure frontend change. The backend already clears a date when the field is submitted empty (`parseFormDateTime("")` → nil in `web/handlers.go:785`, unconditionally merged by `mergeTicket` in `internal/tickets/ticket.go:460`). Each date input gets wrapped in a `.date-row` flex container with a `Clear` button whose inline `onclick` empties the input — the same inline-handler pattern already used in `web/templates/layout.html:37`.

**Tech Stack:** Go `html/template` (templates embedded via `//go:embed`), vanilla JS inline handler, plain CSS. Tests: Go stdlib `testing` + `httptest`, run via `just test`.

**Worktree:** `/home/matt/repos/slowmonster/trees/clear-date-fields` (branch `clear-date-fields`). All paths below are relative to it.

---

### Task 1: Render test for the Clear buttons (failing first)

**Files:**
- Create: `web/ticket_form_internal_test.go`

The `web` package has an internal-test helper `newTestHandlers(t, time.Now)` (defined in `web/recover_internal_test.go`) and renders pages with `h.render(w, r, "<template>.html", pageData{...})` — see `web/csrf_render_internal_test.go` for the pattern. `pageData` is defined in `web/handlers.go:49`; its `Ticket` field is `*tickets.Ticket`.

- [ ] **Step 1: Write the failing test**

```go
package web

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"git.sr.ht/~mr_mattr/slowmonster/internal/tickets"
)

// TestTicketFormHasDateClearButtons ensures the edit form renders a Clear
// button for each datetime-local input. datetime-local inputs are hard to
// empty natively (especially on mobile pickers); without these buttons users
// cannot reliably clear a start time or due date once set.
func TestTicketFormHasDateClearButtons(t *testing.T) {
	t.Parallel()

	h := newTestHandlers(t, time.Now)

	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", http.NoBody)
	w := httptest.NewRecorder()

	now := time.Now()
	h.render(w, r, "ticket_form.html", pageData{
		Title:  "Edit Ticket",
		Ticket: &tickets.Ticket{Description: "has dates", StartTime: &now, DueDate: &now},
	})

	body := w.Body.String()
	for _, id := range []string{"start_time", "due_date"} {
		want := `document.getElementById('` + id + `').value=''`
		if !strings.Contains(body, want) {
			t.Errorf("ticket form must render a Clear button that empties #%s; want substring %q in body:\n%s", id, want, body)
		}
	}
}
```

- [ ] **Step 2: Run the test to verify it fails**

Run: `cd /home/matt/repos/slowmonster/trees/clear-date-fields && just test -run TestTicketFormHasDateClearButtons ./web`
Expected: FAIL with the "must render a Clear button" message for both `start_time` and `due_date`. (If `just` or `go` is missing, run inside `nix-shell`.)

- [ ] **Step 3: Commit**

```bash
git add web/ticket_form_internal_test.go
git commit -m "test: ticket form must render clear buttons for date fields"
```

---

### Task 2: Add the Clear buttons and layout CSS

**Files:**
- Modify: `web/templates/ticket_form.html:46-52`
- Modify: `web/static/style.css` (after the `.ticket-form textarea` rule, ~line 377)

- [ ] **Step 1: Wrap the date inputs and add the buttons**

Replace lines 46–52 of `web/templates/ticket_form.html`:

```html
      <label for="start_time">Start Time</label>
      <input type="datetime-local" id="start_time" name="start_time"
        value="{{if .Ticket}}{{formatDateTimeInput .Ticket.StartTime}}{{end}}">

      <label for="due_date">Due Date</label>
      <input type="datetime-local" id="due_date" name="due_date"
        value="{{if .Ticket}}{{formatDateTimeInput .Ticket.DueDate}}{{end}}">
```

with:

```html
      <label for="start_time">Start Time</label>
      <div class="date-row">
        <input type="datetime-local" id="start_time" name="start_time"
          value="{{if .Ticket}}{{formatDateTimeInput .Ticket.StartTime}}{{end}}">
        <button type="button" class="button secondary small"
          onclick="document.getElementById('start_time').value=''">Clear</button>
      </div>

      <label for="due_date">Due Date</label>
      <div class="date-row">
        <input type="datetime-local" id="due_date" name="due_date"
          value="{{if .Ticket}}{{formatDateTimeInput .Ticket.DueDate}}{{end}}">
        <button type="button" class="button secondary small"
          onclick="document.getElementById('due_date').value=''">Clear</button>
      </div>
```

- [ ] **Step 2: Add the `.date-row` CSS rule**

In `web/static/style.css`, after the `.ticket-form textarea { resize: vertical; }` block (~line 377), add:

```css
.ticket-form .date-row {
  display: flex;
  gap: var(--s-2);
  align-items: center;
}

.ticket-form .date-row input[type="datetime-local"] {
  flex: 1;
  min-width: 0;
}
```

Do NOT restyle the datetime-local inputs beyond the flex sizing — the shared input rule at `style.css:367` deliberately does not cover `.ticket-form input[type="datetime-local"]`, and changing their visual style is out of scope.

- [ ] **Step 3: Run the test to verify it passes**

Run: `cd /home/matt/repos/slowmonster/trees/clear-date-fields && just test -run TestTicketFormHasDateClearButtons ./web`
Expected: PASS

- [ ] **Step 4: Commit**

```bash
git add web/templates/ticket_form.html web/static/style.css
git commit -m "feat: add clear buttons for ticket date fields"
```

---

### Task 3: Full test and lint pass

**Files:** none (verification only)

- [ ] **Step 1: Run the full test suite**

Run: `cd /home/matt/repos/slowmonster/trees/clear-date-fields && just test`
Expected: all packages PASS (`just test` is the repo's run-everything recipe: `go test -race ./...`). Integration tests need a live Postgres and are out of scope.

- [ ] **Step 2: Run the linters**

Run: `cd /home/matt/repos/slowmonster/trees/clear-date-fields && just lint`
Expected: no findings (`just lint` runs golangci-lint and nilaway — the repo's lint-everything recipe). If tools are unavailable, run inside `nix-shell`.

- [ ] **Step 3: Commit the plan/spec docs if not yet committed**

```bash
git add docs/superpowers/
git commit -m "docs: clear-date-fields design and plan"
```
