# Collapsible Ticket Notes Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Collapse the notes block on the ticket detail page to its first 5 lines, expanding to the full text on click.

**Architecture:** Pure-frontend change in `web/`. The notes block is extracted into a named `ticket_notes` template (so a Go render test can target it, matching the existing `ticket_closed_control` pattern), CSS `line-clamp` does the 5-line collapse with a fade, and a small standalone `notes.js` (same shape as `drag.js`) measures overflow and toggles on click. No server, route, or database changes.

**Tech Stack:** Go `html/template`, vanilla JS, CSS. Spec: `docs/superpowers/specs/2026-07-28-notes-collapse-design.md`.

**Worktree:** `/home/matt/repos/slowmonster/trees/notes-collapse` (branch `notes-collapse`). All commands run from that directory.

**Repo conventions that apply here:**
- Test with `just test ./web/...` (wraps `go test -race`). Lint with `just lint`.
- Templates live in `web/templates/*.html`, embedded via `//go:embed templates/*.html` in `web/server.go`. Static files in `web/static/` are embedded via `//go:embed static/*` — a new file there is picked up automatically, no Go changes needed.
- Render tests are internal tests in package `web` using the `newTestHandlers(t, time.Now)` helper (defined in `web/recover_internal_test.go`) and `h.render(w, r, "<template name>", pageData{...})` — see `web/child_count_render_internal_test.go` for the pattern.
- `tickets.Ticket.Notes` is a plain `string` (`internal/tickets/ticket.go:52`).

---

### Task 1: Extract `ticket_notes` template with toggle button (TDD)

**Files:**
- Create: `web/ticket_notes_render_internal_test.go`
- Modify: `web/templates/ticket_detail_partial.html` (notes block at lines 50–55)

- [ ] **Step 1: Write the failing render test**

Create `web/ticket_notes_render_internal_test.go`:

```go
package web

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"git.sr.ht/~mr_mattr/slowmonster/internal/tickets"
)

// TestTicketNotes_RendersCollapseStructure verifies the notes block renders
// the notes text plus the (initially hidden) expand/collapse toggle button
// that notes.js unhides when the content overflows the 5-line clamp.
func TestTicketNotes_RendersCollapseStructure(t *testing.T) {
	t.Parallel()

	h := newTestHandlers(t, time.Now)

	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", http.NoBody)
	w := httptest.NewRecorder()

	h.render(w, r, "ticket_notes", pageData{
		Ticket: &tickets.Ticket{ID: uuid.New(), Description: "X", Notes: "line one\nline two"},
	})
	body := w.Body.String()

	if !strings.Contains(body, `class="ticket-notes"`) {
		t.Fatalf("expected ticket-notes container; got %q", body)
	}

	if !strings.Contains(body, "line one\nline two") {
		t.Fatalf("expected notes text in output; got %q", body)
	}

	if !strings.Contains(body, `class="notes-toggle" hidden`) {
		t.Fatalf("expected hidden notes-toggle button; got %q", body)
	}
}

// TestTicketNotes_EmptyNotesRendersNothing verifies a ticket without notes
// produces no notes block at all.
func TestTicketNotes_EmptyNotesRendersNothing(t *testing.T) {
	t.Parallel()

	h := newTestHandlers(t, time.Now)

	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", http.NoBody)
	w := httptest.NewRecorder()

	h.render(w, r, "ticket_notes", pageData{
		Ticket: &tickets.Ticket{ID: uuid.New(), Description: "X"},
	})
	body := w.Body.String()

	if strings.Contains(body, "ticket-notes") {
		t.Fatalf("expected no notes block for empty notes; got %q", body)
	}
}
```

- [ ] **Step 2: Run the test to verify it fails**

Run: `just test -run TestTicketNotes ./web/...`
Expected: FAIL — the `ticket_notes` template does not exist yet, so `h.render` writes an error/empty body and the `ticket-notes` assertion fails.

- [ ] **Step 3: Extract the template**

In `web/templates/ticket_detail_partial.html`, replace this block (currently lines 50–55, inside `ticket_detail_partial.html`):

```html
  {{if .Ticket.Notes}}
  <div class="ticket-notes">
    <h2>Notes</h2>
    <pre>{{.Ticket.Notes}}</pre>
  </div>
  {{end}}
```

with:

```html
  {{template "ticket_notes" .}}
```

and add this new define at the top of the file (before `{{define "ticket_closed_control"}}`):

```html
{{define "ticket_notes"}}
{{if .Ticket.Notes}}
<div class="ticket-notes">
  <h2>Notes</h2>
  <pre>{{.Ticket.Notes}}</pre>
  <button type="button" class="notes-toggle" hidden>Show more ▾</button>
</div>
{{end}}
{{end}}
```

Note the `hidden` attribute: the button is invisible by default so the no-JS and short-notes cases look exactly like today; `notes.js` (Task 3) unhides it only when the notes actually overflow.

- [ ] **Step 4: Run the test to verify it passes**

Run: `just test -run TestTicketNotes ./web/...`
Expected: PASS (both tests)

- [ ] **Step 5: Run the full web package tests**

Run: `just test ./web/...`
Expected: PASS — confirms the template extraction didn't break other render tests.

- [ ] **Step 6: Commit**

```bash
git add web/ticket_notes_render_internal_test.go web/templates/ticket_detail_partial.html
git commit -m "feat(web): extract ticket_notes template with collapse toggle button"
```

---

### Task 2: CSS for the 5-line clamp, fade, and toggle

**Files:**
- Modify: `web/static/style.css` (the `.ticket-notes` rules end at line 253; insert after `.ticket-notes pre`)

- [ ] **Step 1: Add the collapse rules**

In `web/static/style.css`, directly after the existing `.ticket-notes pre` rule (lines 249–253):

```css
.ticket-notes.expandable {
  cursor: pointer;
}

.ticket-notes pre.collapsed {
  display: -webkit-box;
  -webkit-box-orient: vertical;
  -webkit-line-clamp: 5;
  line-clamp: 5;
  overflow: hidden;
  position: relative;
}

.ticket-notes pre.collapsed::after {
  content: "";
  position: absolute;
  inset: auto 0 0 0;
  height: 1.5em;
  background: linear-gradient(transparent, var(--color-surface));
}

.notes-toggle {
  display: block;
  margin-top: 0.5rem;
  padding: 0;
  border: none;
  background: none;
  color: var(--color-muted);
  font-size: var(--fs-sm);
  cursor: pointer;
}
```

(`--color-surface`, `--color-muted`, and `--fs-sm` are existing variables already used by the `.ticket-notes` and `.timer-running` rules.)

- [ ] **Step 2: Commit**

```bash
git add web/static/style.css
git commit -m "feat(web): styles for collapsed ticket notes"
```

---

### Task 3: `notes.js` toggle script

**Files:**
- Create: `web/static/notes.js`
- Modify: `web/templates/layout.html` (script tags at lines 5–7 of the `head` define)

- [ ] **Step 1: Create the script**

Create `web/static/notes.js` (mirrors the structure of `web/static/drag.js`: IIFE, init on `DOMContentLoaded` + `htmx:afterSwap`):

```js
// Collapse long ticket notes to a 5-line preview; clicking toggles the full text.
(function () {
  function initNotes() {
    document.querySelectorAll(".ticket-notes").forEach(function (notes) {
      var pre = notes.querySelector("pre");
      var toggle = notes.querySelector(".notes-toggle");
      if (!pre || !toggle || notes.dataset.notesInit) return;
      notes.dataset.notesInit = "true";
      pre.classList.add("collapsed");
      if (pre.scrollHeight > pre.clientHeight) {
        notes.classList.add("expandable");
        toggle.hidden = false;
      } else {
        pre.classList.remove("collapsed");
      }
    });
  }

  document.addEventListener("click", function (event) {
    var notes = event.target.closest(".ticket-notes.expandable");
    if (!notes) return;
    var pre = notes.querySelector("pre");
    var toggle = notes.querySelector(".notes-toggle");
    var collapsed = pre.classList.toggle("collapsed");
    toggle.textContent = collapsed ? "Show more ▾" : "Show less ▴";
  });

  document.addEventListener("DOMContentLoaded", initNotes);
  document.body.addEventListener("htmx:afterSwap", initNotes);
})();
```

Notes on the design:
- `dataset.notesInit` guards double-init (htmx swaps replace the element, so fresh swaps get a fresh, unguarded element — same idea as `list._sortable` in `drag.js`).
- The overflow check (`scrollHeight > clientHeight`) only works after `collapsed` is applied, hence add-then-measure-then-maybe-remove.
- The click listener is delegated on `document`, so it works for content swapped in later without rebinding, and only fires for `.expandable` blocks (short notes never get that class).

- [ ] **Step 2: Load the script in the layout**

In `web/templates/layout.html`, after line 7 (`<script src="/static/drag.js" defer></script>`), add:

```html
<script src="/static/notes.js" defer></script>
```

No Go changes are needed: `//go:embed static/*` in `web/server.go` picks up the new file.

- [ ] **Step 3: Verify the embedded file is served**

Run: `just test ./web/...`
Expected: PASS (existing tests exercise the embedded FS; a missing/mis-pathed file would surface as a template or embed failure at package init).

- [ ] **Step 4: Commit**

```bash
git add web/static/notes.js web/templates/layout.html
git commit -m "feat(web): collapse long ticket notes to 5 lines with click-to-expand"
```

---

### Task 4: Full verification

**Files:** none (verification only)

- [ ] **Step 1: Run the full test suite**

Run: `just test`
Expected: all packages `ok` (matches the clean baseline recorded when the worktree was created).

- [ ] **Step 2: Run the linters**

Run: `just lint`
Expected: no findings. (Only Go files changed are the new test; lint covers it.)

- [ ] **Step 3: Manual browser verification**

This repo has no JS test infrastructure, so the clamp/toggle behavior is checked by hand:

1. Run `just dev` (starts Postgres + migrate + server on :8080; `just seed` if the db is empty).
2. Open a ticket whose notes exceed 5 lines: notes show 5 lines with a fade and "Show more ▾"; the block has a pointer cursor. Click → full notes + "Show less ▴". Click again → collapsed.
3. Open a ticket with ≤5 lines of notes: no fade, no button, no pointer cursor — identical to before this change.
4. Open a ticket with no notes: no notes block at all.
5. Navigate between tickets via an htmx swap (e.g. click into a child ticket from the detail page) and confirm the freshly swapped notes are collapsed again.

Record the results (pass/fail per case) in the final report.
