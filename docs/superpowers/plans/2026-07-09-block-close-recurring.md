# Block Closing a Recurring Ticket Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Refuse to set `closed_at` on a ticket that still carries recurrence fields, returning a message that instructs the user to remove those fields before closing.

**Architecture:** Enforce in the shared core `internal/tickets.UpdateTicket` via a new pure guard (`checkNotRecurringOnClose`) and sentinel error (`ErrCannotCloseRecurring`), so every client (web, `slowmo sync`/vim, MCP, CLI, gRPC) inherits the behavior. The web UI additionally surfaces the message inline in the close-control fragment. No migration, no `.proto` change.

**Tech Stack:** Go 1.26, pgx (`internal/tickets`), `html/template` + htmx (`web/`), `just` for test/lint.

**Spec:** `docs/superpowers/specs/2026-07-09-block-close-recurring-design.md`

**Working directory:** the `block-close-recurring` worktree at `/home/matt/repos/slowmonster/trees/block-close-recurring`. Run all commands from there.

---

## File Structure

- `internal/tickets/ticket.go` — add `ErrCannotCloseRecurring`, add `checkNotRecurringOnClose`, call it in `UpdateTicket`. (existing file, ~490 lines; sentinel errors and close checks already live here)
- `internal/tickets/export_test.go` — re-export the guard for the external test package (`tickets_test`).
- `internal/tickets/close_recurring_test.go` — **new** unit test for the guard (package `tickets_test`).
- `web/handlers.go` — surface the sentinel in `toggleClosed` (inline fragment) and `updateTicket` (400).
- `web/templates/ticket_detail_partial.html` — render `.Error` inside the `ticket_closed_control` block.
- `web/ticket_closed_internal_test.go` — **new** template render test (package `web`).

---

## Task 1: Core guard, sentinel error, and UpdateTicket hook

**Files:**
- Test: `internal/tickets/close_recurring_test.go` (create)
- Modify: `internal/tickets/export_test.go`
- Modify: `internal/tickets/ticket.go` (add error near line 21; add guard near `checkClosable` ~line 411; call in `UpdateTicket` ~line 345)

- [ ] **Step 1: Write the failing test**

Create `internal/tickets/close_recurring_test.go`:

```go
package tickets_test

import (
	"errors"
	"testing"
	"time"

	"git.sr.ht/~mr_mattr/slowmonster/internal/tickets"
)

func TestCheckNotRecurringOnClose(t *testing.T) {
	t.Parallel()

	now := time.Date(2025, time.January, 1, 0, 0, 0, 0, time.UTC)
	int64p := func(i int64) *int64 { return &i }
	strp := func(s string) *string { return &s }
	timep := func(tm time.Time) *time.Time { return &tm }

	tests := []struct {
		name    string
		old     tickets.Ticket
		updated tickets.Ticket
		wantErr error
	}{
		{
			name:    "open to closed while recurring is refused",
			old:     tickets.Ticket{},
			updated: tickets.Ticket{ClosedAt: timep(now), RecurrenceCount: int64p(1), RecurrenceUnit: strp("week")},
			wantErr: tickets.ErrCannotCloseRecurring,
		},
		{
			name:    "open to closed without recurrence is allowed",
			old:     tickets.Ticket{},
			updated: tickets.Ticket{ClosedAt: timep(now)},
			wantErr: nil,
		},
		{
			name:    "already closed recurring re-save is allowed",
			old:     tickets.Ticket{ClosedAt: timep(now), RecurrenceCount: int64p(1), RecurrenceUnit: strp("week")},
			updated: tickets.Ticket{ClosedAt: timep(now), RecurrenceCount: int64p(1), RecurrenceUnit: strp("week")},
			wantErr: nil,
		},
		{
			name:    "un-closing a recurring ticket is allowed",
			old:     tickets.Ticket{ClosedAt: timep(now), RecurrenceCount: int64p(1), RecurrenceUnit: strp("week")},
			updated: tickets.Ticket{RecurrenceCount: int64p(1), RecurrenceUnit: strp("week")},
			wantErr: nil,
		},
		{
			name:    "no close transition on a recurring ticket is allowed",
			old:     tickets.Ticket{RecurrenceCount: int64p(1), RecurrenceUnit: strp("week")},
			updated: tickets.Ticket{RecurrenceCount: int64p(1), RecurrenceUnit: strp("week")},
			wantErr: nil,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			err := tickets.CheckNotRecurringOnClose(&tc.old, &tc.updated)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("CheckNotRecurringOnClose() = %v, want %v", err, tc.wantErr)
			}
		})
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `just test -run TestCheckNotRecurringOnClose ./internal/tickets/...`
Expected: FAIL — build error `undefined: tickets.CheckNotRecurringOnClose` and `undefined: tickets.ErrCannotCloseRecurring`.

- [ ] **Step 3: Add the sentinel error**

In `internal/tickets/ticket.go`, immediately after the `ErrUnclosedDescendants` declaration (around line 21):

```go
// ErrCannotCloseRecurring is returned when an update would close a ticket
// that still has its recurrence fields set. The user must clear
// recurrence_count / recurrence_unit before the ticket can be closed.
var ErrCannotCloseRecurring = errors.New(
	"cannot close a recurring ticket; remove the recurrence fields (recurrence_count, recurrence_unit) before closing",
)
```

- [ ] **Step 4: Add the guard function**

In `internal/tickets/ticket.go`, immediately after the `checkClosable` function (ends around line 429):

```go
// checkNotRecurringOnClose returns ErrCannotCloseRecurring if the update
// closes a ticket that still carries recurrence fields. It is a no-op
// unless the update transitions the ticket from open to closed.
func checkNotRecurringOnClose(old, updated *Ticket) error {
	if old.ClosedAt != nil || updated.ClosedAt == nil {
		return nil
	}

	if updated.RecurrenceCount != nil {
		return ErrCannotCloseRecurring
	}

	return nil
}
```

- [ ] **Step 5: Re-export the guard for the test package**

In `internal/tickets/export_test.go`, add at the end of the file (before or after the existing hooks):

```go
func CheckNotRecurringOnClose(old, updated *Ticket) error { return checkNotRecurringOnClose(old, updated) }
```

- [ ] **Step 6: Run test to verify it passes**

Run: `just test -run TestCheckNotRecurringOnClose ./internal/tickets/...`
Expected: PASS (all five sub-tests).

- [ ] **Step 7: Hook the guard into UpdateTicket**

In `internal/tickets/ticket.go`, inside `UpdateTicket`, immediately before the existing `checkClosable` call (currently at line 345). Change this block:

```go
	if closeErr := checkClosable(ctx, userID, &originalOld, newTicket); closeErr != nil {
		return &Ticket{}, closeErr
	}
```

to:

```go
	if recErr := checkNotRecurringOnClose(&originalOld, newTicket); recErr != nil {
		return &Ticket{}, recErr
	}

	if closeErr := checkClosable(ctx, userID, &originalOld, newTicket); closeErr != nil {
		return &Ticket{}, closeErr
	}
```

- [ ] **Step 8: Verify the package builds and the whole tickets suite passes**

Run: `just test ./internal/tickets/...`
Expected: PASS (no build errors; the guard test and all existing recurrence/validate tests pass).

- [ ] **Step 9: Lint**

Run: `just lint`
Expected: clean (golangci-lint + nilaway). If nilaway flags the new pointer dereferences, note that `checkNotRecurringOnClose` guards `updated.ClosedAt == nil` and only reads `updated.RecurrenceCount` (a pointer compared to nil, never dereferenced), so no fix should be needed.

- [ ] **Step 10: Commit**

```bash
git add internal/tickets/ticket.go internal/tickets/export_test.go internal/tickets/close_recurring_test.go
git commit -m "feat(tickets): refuse to close a recurring ticket

Add ErrCannotCloseRecurring and checkNotRecurringOnClose guard, wired
into UpdateTicket before the descendants check. Fires only on the
open->closed transition when recurrence_count is set. All clients
inherit the refusal.

🤖 Generated with [Claude Code](https://claude.com/claude-code)

Co-Authored-By: Claude Code <noreply@anthropic.com>"
```

---

## Task 2: Web UI — render the message in the close control

**Files:**
- Test: `web/ticket_closed_internal_test.go` (create)
- Modify: `web/templates/ticket_detail_partial.html` (the `ticket_closed_control` define block, lines 1-12)
- Modify: `web/handlers.go` (`toggleClosed` ~line 489; `updateTicket` ~line 447)

- [ ] **Step 1: Write the failing template test**

Create `web/ticket_closed_internal_test.go`:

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

// TestTicketClosedControl_RendersError verifies the close control shows the
// refusal message when pageData.Error is set, and leaves the checkbox
// unchecked (the close was not persisted).
func TestTicketClosedControl_RendersError(t *testing.T) {
	t.Parallel()

	h := newTestHandlers(t, time.Now)

	id := uuid.New()
	msg := "cannot close a recurring ticket; remove the recurrence fields"
	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/tickets/"+id.String(), http.NoBody)
	w := httptest.NewRecorder()

	h.render(w, r, "ticket_closed_control", pageData{Ticket: &tickets.Ticket{ID: id}, Error: msg})

	body := w.Body.String()
	if !strings.Contains(body, msg) {
		t.Fatalf("body missing error %q; got %q", msg, body)
	}

	if strings.Contains(body, "checked") {
		t.Fatalf("refused close should leave checkbox unchecked; got %q", body)
	}
}

// TestTicketClosedControl_NoError verifies no error span renders when Error is
// empty.
func TestTicketClosedControl_NoError(t *testing.T) {
	t.Parallel()

	h := newTestHandlers(t, time.Now)

	id := uuid.New()
	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/tickets/"+id.String(), http.NoBody)
	w := httptest.NewRecorder()

	h.render(w, r, "ticket_closed_control", pageData{Ticket: &tickets.Ticket{ID: id}})

	body := w.Body.String()
	if strings.Contains(body, `class="error"`) {
		t.Fatalf("expected no error span when Error is empty; got %q", body)
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `just test -run TestTicketClosedControl ./web/...`
Expected: `TestTicketClosedControl_RendersError` FAILs (message absent — the template does not render `.Error` yet); `TestTicketClosedControl_NoError` passes.

- [ ] **Step 3: Render the error in the template**

In `web/templates/ticket_detail_partial.html`, in the `ticket_closed_control` block, add the error span after the closed-at span. Change:

```html
  {{if .Ticket.ClosedAt}}<span class="ticket-closed-at">{{formatDateTime .Ticket.ClosedAt}}</span>{{end}}
</div>
{{end}}
```

to:

```html
  {{if .Ticket.ClosedAt}}<span class="ticket-closed-at">{{formatDateTime .Ticket.ClosedAt}}</span>{{end}}
  {{if .Error}}<span class="error">{{.Error}}</span>{{end}}
</div>
{{end}}
```

(Only the first `{{end}}` in that snippet closes the `ticket_closed_control` block; be sure to edit the closing `</div>`/`{{end}}` pair belonging to `ticket_closed_control`, lines 11-12, not the `ticket_completed_control` block below it.)

- [ ] **Step 4: Run test to verify it passes**

Run: `just test -run TestTicketClosedControl ./web/...`
Expected: PASS (both tests).

- [ ] **Step 5: Wire the sentinel into `toggleClosed`**

In `web/handlers.go`, `toggleClosed`. Replace this block (currently ~lines 489-496):

```go
	ticket, err = tickets.UpdateTicket(r.Context(), userID, ticket)
	if err != nil {
		h.serverError(w, "toggling closed", err)

		return
	}

	h.render(w, r, "ticket_closed_control", pageData{Ticket: ticket})
```

with:

```go
	updated, updErr := tickets.UpdateTicket(r.Context(), userID, ticket)
	if updErr != nil {
		if errors.Is(updErr, tickets.ErrCannotCloseRecurring) {
			// The refusal only fires on the open->closed transition, so the
			// DB still has this ticket open. Undo the optimistic in-memory
			// close and re-render the control with the reason.
			ticket.ClosedAt = nil
			h.render(w, r, "ticket_closed_control", pageData{Ticket: ticket, Error: updErr.Error()})

			return
		}

		h.serverError(w, "toggling closed", updErr)

		return
	}

	h.render(w, r, "ticket_closed_control", pageData{Ticket: updated})
```

Rationale for the new `updated` variable: `UpdateTicket` returns `&Ticket{}` (empty) on error, so reassigning `ticket` would discard the loaded fields needed for the error re-render.

- [ ] **Step 6: Wire the sentinel into the form `updateTicket` path**

In `web/handlers.go`, `updateTicket`. Replace this block (currently ~lines 447-451):

```go
	if _, updErr := tickets.UpdateTicket(r.Context(), userID, ticket); updErr != nil {
		h.serverError(w, "updating ticket", updErr)

		return
	}
```

with:

```go
	if _, updErr := tickets.UpdateTicket(r.Context(), userID, ticket); updErr != nil {
		if errors.Is(updErr, tickets.ErrCannotCloseRecurring) {
			http.Error(w, updErr.Error(), http.StatusBadRequest)

			return
		}

		h.serverError(w, "updating ticket", updErr)

		return
	}
```

- [ ] **Step 7: Build the web package and run its tests**

Run: `just test ./web/...`
Expected: PASS — the new template tests plus all existing web tests. (`errors`, `net/http`, and `tickets` are already imported in `handlers.go`, so no import changes are needed.)

- [ ] **Step 8: Lint**

Run: `just lint`
Expected: clean.

- [ ] **Step 9: Commit**

```bash
git add web/handlers.go web/templates/ticket_detail_partial.html web/ticket_closed_internal_test.go
git commit -m "feat(web): show refusal message when closing a recurring ticket

toggleClosed re-renders the close control at 200 with the reason (a
non-2xx would not swap under htmx); the form update path returns 400.
Adds the error span to the ticket_closed_control template.

🤖 Generated with [Claude Code](https://claude.com/claude-code)

Co-Authored-By: Claude Code <noreply@anthropic.com>"
```

---

## Task 3: Full verification

**Files:** none (verification only)

- [ ] **Step 1: Run the full test suite**

Run: `just test`
Expected: PASS across all packages (`-race`).

- [ ] **Step 2: Run the full lint**

Run: `just lint`
Expected: clean (golangci-lint + nilaway).

- [ ] **Step 3: Confirm no unrelated changes**

Run: `git status` and `git log --oneline main..HEAD`
Expected: only the two feature commits from Tasks 1 and 2 plus the spec commit; working tree clean.

---

## Notes on clients not requiring code changes

- **`slowmo sync` / vim:** closing via `ticket.slowmo.yaml` (setting `closed_at: NOW` while recurrence fields remain) will get `ErrCannotCloseRecurring` back from gRPC `UpdateTicket`; `sync push` already writes push failures into the file's `sync_errors` field, so the message surfaces there. No change.
- **MCP / CLI:** both return the `UpdateTicket` error directly, which now carries the message. No change.

These are asserted by the shared-core guard in Task 1; no additional tasks are needed. If manual confirmation is desired, exercise `just dev` and attempt a close via each surface.
