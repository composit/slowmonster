# Time Start/End Edit Feedback Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Give the user visible in-flight, success, and error feedback when editing a Time's start/end (and adding a Time) on the edit-ticket screen, all inline in the row.

**Architecture:** Server-rendered HTML + HTMX, matching the existing pattern. The `time_row.html` fragment gains an in-flight "Saving…" indicator (HTMX `htmx-indicator`), a disable-on-submit Save button (`hx-disabled-elt`), and a conditional feedback span ("Saved ✓" / inline error). Handlers re-render the row with the right status: 200+`Saved` on success, **422** with an inline error (preserving typed values) on validation failure, 500 inline on DB error. One global `htmx:beforeSwap` hook lets HTMX swap the 422/500 bodies in instead of discarding them.

**Tech Stack:** Go `html/template` + `net/http`, HTMX 2.0.4, CSS. Tests are internal package tests (`package web`) using the existing `newTestHandlers(t, ...)` helper; run with `just test` (`go test -race ./...`), lint with `just lint`, format with `just format`.

All paths below are relative to the worktree root `/home/matt/repos/slowmonster/trees/time-edit-feedback`.

---

## File Structure

- `web/handlers.go` — add `Saved bool` to `pageData`; add `renderStatus` helper; refactor `render` to delegate; change `updateTime` and `createTime` feedback/status. (modify)
- `web/templates/time_row.html` — in-flight indicator, `hx-disabled-elt`, feedback span. (modify)
- `web/templates/layout.html` — global `htmx:beforeSwap` error-swap hook. (modify)
- `web/static/style.css` — `--color-success` token, `.time-saving`, `.save-ok` + keyframe. (modify)
- `web/time_row_render_internal_test.go` — render-layer tests for the fragment. (create)
- `web/handlers_time_internal_test.go` — `updateTime` validation/status tests. (create)
- `web/render_status_internal_test.go` — test for the `renderStatus` helper. (create)

---

## Task 1: `Saved` field + status-aware render helper

**Files:**
- Modify: `web/handlers.go` (struct `pageData` ~L48-84; func `render` L690-707)
- Test: `web/render_status_internal_test.go` (create)

- [ ] **Step 1: Write the failing test**

Create `web/render_status_internal_test.go`:

```go
package web

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// TestRenderStatusWritesStatus verifies renderStatus emits the chosen HTTP
// status while still writing the template body (render's default is 200).
func TestRenderStatusWritesStatus(t *testing.T) {
	t.Parallel()

	h := newTestHandlers(t, time.Now)

	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", http.NoBody)
	w := httptest.NewRecorder()

	h.renderStatus(w, r, http.StatusUnprocessableEntity, "healthz_body_unused", pageData{})

	if w.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusUnprocessableEntity)
	}
}
```

Note: `"healthz_body_unused"` is an intentionally unknown template name; `renderWithLoc` logs a render error but the status must already be written. This isolates the status-writing behavior from any specific template.

- [ ] **Step 2: Run test to verify it fails**

Run: `just test -run TestRenderStatusWritesStatus ./web/`
Expected: FAIL — `h.renderStatus` undefined (compile error).

- [ ] **Step 3: Add the `Saved` field and the helper**

In `web/handlers.go`, add a field to `pageData` (place it next to the other bool fields near `TimezoneIsSet`):

```go
	TimezoneIsSet     bool
	Saved             bool
```

Replace the existing `render` function (L690-707) with a thin delegator plus the new `renderStatus`:

```go
//nolint:gocritic // hugeParam: pageData is passed by value to keep callers passing literals.
func (h *handlers) render(w http.ResponseWriter, r *http.Request, name string, data pageData) {
	h.renderStatus(w, r, http.StatusOK, name, data)
}

// renderStatus renders name at the given HTTP status. It performs all header
// mutations (CSRF cookie) BEFORE WriteHeader, then writes the template body.
// Used for non-2xx fragment responses (validation/server errors) that HTMX
// must still swap in.
//
//nolint:gocritic // hugeParam: pageData is passed by value to mirror render and keep callers passing literals.
func (h *handlers) renderStatus(w http.ResponseWriter, r *http.Request, status int, name string, data pageData) {
	if data.CSRFToken == "" {
		data.CSRFToken = h.ensureCSRFTokenForReq(w, r)
	}

	loc, ok := r.Context().Value(keys.Timezone{}).(*time.Location)
	if !ok || loc == nil {
		loc = time.UTC
	}

	isSet, _ := r.Context().Value(keys.TimezoneIsSet{}).(bool) //nolint:errcheck // comma-ok: an absent flag correctly defaults to false

	if userID, ok := r.Context().Value(keys.UserID{}).(uuid.UUID); ok {
		data.RunningTimers = loadRunningTimers(r.Context(), userID)
	}

	w.WriteHeader(status)

	h.renderWithLoc(w, name, data, loc, isSet)
}
```

This is the body of the old `render` verbatim, with `w.WriteHeader(status)` inserted immediately before `renderWithLoc`. All existing `render` callers are unchanged (they now route through `renderStatus(…, http.StatusOK, …)`).

- [ ] **Step 4: Run test to verify it passes**

Run: `just test -run TestRenderStatusWritesStatus ./web/`
Expected: PASS.

- [ ] **Step 5: Run the full web package to confirm no regression in existing render tests**

Run: `just test ./web/`
Expected: PASS (existing `*_render_internal_test.go` tests still green — they call `render`, which now delegates).

- [ ] **Step 6: Commit**

```bash
git add web/handlers.go web/render_status_internal_test.go
git commit -m "feat(web): add Saved field and status-aware renderStatus helper"
```

---

## Task 2: `time_row.html` in-flight + feedback markup

**Files:**
- Modify: `web/templates/time_row.html` (whole file, L1-24)
- Test: `web/time_row_render_internal_test.go` (create)

- [ ] **Step 1: Write the failing tests**

Create `web/time_row_render_internal_test.go`:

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

func renderTimeRow(t *testing.T, data pageData) string {
	t.Helper()

	h := newTestHandlers(t, time.Now)
	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", http.NoBody)
	w := httptest.NewRecorder()
	h.render(w, r, "time_row.html", data)

	return w.Body.String()
}

// TestTimeRow_AlwaysRendersInFlightControls verifies every row carries the
// in-flight affordances: a disabled-on-submit Save button and a "Saving…"
// indicator.
func TestTimeRow_AlwaysRendersInFlightControls(t *testing.T) {
	t.Parallel()

	start := time.Date(2026, 6, 24, 9, 0, 0, 0, time.UTC)
	body := renderTimeRow(t, pageData{Time: &tickets.Time{ID: uuid.New(), StartedAt: &start}})

	if !strings.Contains(body, `hx-disabled-elt="this"`) {
		t.Errorf("expected Save button to disable on submit; got %q", body)
	}

	if !strings.Contains(body, "Saving…") {
		t.Errorf("expected in-flight indicator; got %q", body)
	}

	if !strings.Contains(body, "htmx-indicator") {
		t.Errorf("expected htmx-indicator class on the in-flight marker; got %q", body)
	}
}

// TestTimeRow_SavedMarker verifies the transient success marker renders only
// when Saved is set.
func TestTimeRow_SavedMarker(t *testing.T) {
	t.Parallel()

	start := time.Date(2026, 6, 24, 9, 0, 0, 0, time.UTC)
	id := uuid.New()

	with := renderTimeRow(t, pageData{Time: &tickets.Time{ID: id, StartedAt: &start}, Saved: true})
	if !strings.Contains(with, "Saved ✓") {
		t.Errorf("expected success marker when Saved=true; got %q", with)
	}

	without := renderTimeRow(t, pageData{Time: &tickets.Time{ID: id, StartedAt: &start}})
	if strings.Contains(without, "Saved ✓") {
		t.Errorf("did not expect success marker when Saved=false; got %q", without)
	}
}

// TestTimeRow_ErrorMarker verifies an inline error renders, takes precedence
// over the success marker, and leaves the row editable.
func TestTimeRow_ErrorMarker(t *testing.T) {
	t.Parallel()

	start := time.Date(2026, 6, 24, 9, 0, 0, 0, time.UTC)
	body := renderTimeRow(t, pageData{
		Time:  &tickets.Time{ID: uuid.New(), StartedAt: &start},
		Error: "ended_at must be after started_at",
		Saved: true, // Error must win over Saved.
	})

	if !strings.Contains(body, "ended_at must be after started_at") {
		t.Errorf("expected inline error text; got %q", body)
	}

	if !strings.Contains(body, `class="error`) {
		t.Errorf("expected .error styling on the inline error; got %q", body)
	}

	if strings.Contains(body, "Saved ✓") {
		t.Errorf("success marker must not show alongside an error; got %q", body)
	}

	if !strings.Contains(body, `type="datetime-local"`) {
		t.Errorf("error row must remain editable; got %q", body)
	}
}
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `just test -run TestTimeRow ./web/`
Expected: FAIL — `Saving…`, `hx-disabled-elt`, `Saved ✓`, and inline-error assertions all fail against the current template.

- [ ] **Step 3: Replace the template**

Replace the entire contents of `web/templates/time_row.html` with:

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
    hx-swap="outerHTML"
    hx-disabled-elt="this">
    Save
  </button>
  <span class="htmx-indicator time-saving" aria-live="polite">Saving…</span>
  <button type="button" class="button danger small"
    hx-delete="/times/{{.Time.ID}}"
    hx-target="#time-{{.Time.ID}}"
    hx-swap="outerHTML">
    Delete
  </button>
  {{if .Error}}
    <span class="error time-feedback" role="alert">{{.Error}}</span>
  {{else if .Saved}}
    <span class="save-ok time-feedback" role="status">Saved ✓</span>
  {{end}}
</div>
{{end}}
```

- [ ] **Step 4: Run tests to verify they pass**

Run: `just test -run TestTimeRow ./web/`
Expected: PASS (all three tests).

- [ ] **Step 5: Commit**

```bash
git add web/templates/time_row.html web/time_row_render_internal_test.go
git commit -m "feat(web): in-flight + success/error feedback in time_row fragment"
```

---

## Task 3: CSS for in-flight and fading success marker

**Files:**
- Modify: `web/static/style.css` (`:root` block ~L3-14 for the token; append rules near the existing `.error` rule ~L426)

- [ ] **Step 1: Add the success color token**

In `web/static/style.css`, inside the `:root` block (next to `--color-muted: #8b9098;` / `--color-danger: #f0564a;`), add:

```css
  --color-success: #3ba55d;
```

- [ ] **Step 2: Add the feedback rules**

Append near the existing `.error` rule (around L426-434):

```css
.time-feedback { margin-left: var(--s-2); font-size: var(--fs-sm); }

.time-saving { color: var(--color-muted); font-size: var(--fs-sm); }

/* Transient success marker: hold, then fade. No JS/timers. */
.save-ok {
  color: var(--color-success);
  animation: saveOkFade 2s ease forwards;
}

@keyframes saveOkFade {
  0%, 70% { opacity: 1; }
  100%    { opacity: 0; }
}

@media (prefers-reduced-motion: reduce) {
  .save-ok { animation: none; }
}
```

(The `.error` rule already adds padding/background; `.time-feedback` only adjusts spacing/size and composes with it.)

- [ ] **Step 3: Verify the stylesheet still serves and the build is clean**

Run: `just test ./web/`
Expected: PASS (CSS is embedded via `embed.FS`; this confirms the package still builds and templates/static embed cleanly). CSS itself has no unit test — it is verified manually in Task 7.

- [ ] **Step 4: Commit**

```bash
git add web/static/style.css
git commit -m "style(web): in-flight and fading success-marker styles for time rows"
```

---

## Task 4: Global `htmx:beforeSwap` error-swap hook

**Files:**
- Modify: `web/templates/layout.html` (the `head` block, after the existing `htmx:configRequest` listener, L9-14)
- Test: add a case to `web/time_row_render_internal_test.go`

- [ ] **Step 1: Write the failing test**

Append to `web/time_row_render_internal_test.go`:

```go
// TestHead_AllowsErrorSwap verifies the head template installs the global
// htmx:beforeSwap hook so 422/500 fragment bodies are swapped in (HTMX
// discards non-2xx by default).
func TestHead_AllowsErrorSwap(t *testing.T) {
	t.Parallel()

	h := newTestHandlers(t, time.Now)
	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", http.NoBody)
	w := httptest.NewRecorder()
	h.render(w, r, "head", pageData{})
	body := w.Body.String()

	if !strings.Contains(body, "htmx:beforeSwap") {
		t.Fatalf("expected global htmx:beforeSwap hook in head; got %q", body)
	}

	if !strings.Contains(body, "shouldSwap") {
		t.Fatalf("expected shouldSwap opt-in for error statuses; got %q", body)
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `just test -run TestHead_AllowsErrorSwap ./web/`
Expected: FAIL — `htmx:beforeSwap` not present in the head template.

- [ ] **Step 3: Add the hook**

In `web/templates/layout.html`, extend the existing `<script>` block in the `head` definition (currently L9-14). Replace it with:

```html
<script>
document.addEventListener('htmx:configRequest', function(event) {
  var meta = document.querySelector('meta[name="csrf-token"]');
  if (meta) event.detail.headers['X-CSRF-Token'] = meta.getAttribute('content');
});
document.addEventListener('htmx:beforeSwap', function(event) {
  var status = event.detail.xhr.status;
  if (status === 422 || status === 500) {
    event.detail.shouldSwap = true;
    event.detail.isError = false; // we render the error inline; suppress console noise
  }
});
</script>
```

- [ ] **Step 4: Run test to verify it passes**

Run: `just test -run TestHead_AllowsErrorSwap ./web/`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add web/templates/layout.html web/time_row_render_internal_test.go
git commit -m "feat(web): swap in 422/500 fragment bodies via global htmx:beforeSwap"
```

---

## Task 5: `updateTime` — success marker, 422 validation, inline errors

**Files:**
- Modify: `web/handlers.go` func `updateTime` (L924-972)
- Test: `web/handlers_time_internal_test.go` (create)

The validation branches in `updateTime` run **before** the DB call, so they are unit-testable without a database. The success and DB-error branches require Postgres and are covered by manual/integration verification (Task 7), not here.

- [ ] **Step 1: Write the failing tests**

Create `web/handlers_time_internal_test.go`:

```go
package web

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"git.sr.ht/~mr_mattr/slowmonster/internal/keys"
)

// postUpdateTime drives updateTime with a urlencoded body and a path id,
// stashing a userID so userIDFromRequest does not panic. The validation
// branches return before any DB access.
func postUpdateTime(t *testing.T, body string) *httptest.ResponseRecorder {
	t.Helper()

	h := newTestHandlers(t, time.Now)

	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/times/x",
		strings.NewReader(body))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.SetPathValue("id", uuid.New().String())
	req = req.WithContext(context.WithValue(req.Context(), keys.UserID{}, uuid.New()))

	rr := httptest.NewRecorder()
	h.updateTime(rr, req)

	return rr
}

// TestUpdateTime_MissingStartReturns422 verifies a missing started_at yields
// 422 (not 400) with an inline error inside a still-editable row.
func TestUpdateTime_MissingStartReturns422(t *testing.T) {
	t.Parallel()

	rr := postUpdateTime(t, "started_at=&ended_at=")

	if rr.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want %d", rr.Code, http.StatusUnprocessableEntity)
	}

	body := rr.Body.String()
	if !strings.Contains(body, "started_at is required") {
		t.Errorf("expected inline error message; got %q", body)
	}

	if !strings.Contains(body, `type="datetime-local"`) {
		t.Errorf("expected an editable row in the error response; got %q", body)
	}
}

// TestUpdateTime_EndBeforeStartReturns422 verifies the end<=start branch yields
// 422 with the message and preserves the submitted start value.
func TestUpdateTime_EndBeforeStartReturns422(t *testing.T) {
	t.Parallel()

	rr := postUpdateTime(t, "started_at=2026-06-24T10:00&ended_at=2026-06-24T09:00")

	if rr.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want %d", rr.Code, http.StatusUnprocessableEntity)
	}

	body := rr.Body.String()
	if !strings.Contains(body, "ended_at must be after started_at") {
		t.Errorf("expected inline error message; got %q", body)
	}

	if !strings.Contains(body, "2026-06-24T10:00") {
		t.Errorf("expected submitted start value preserved in the row; got %q", body)
	}
}
```

Note on the timezone: `locFromRequest` returns UTC when no zone is on the context (test requests carry none), so `parseFormDateTime` interprets `2026-06-24T10:00` in UTC and `formatDateTimeInput` formats it back to the same wall-clock string — hence the preserved-value assertion holds.

- [ ] **Step 2: Run tests to verify they fail**

Run: `just test -run TestUpdateTime ./web/`
Expected: FAIL — current handler returns 400 via `http.Error` with a plain-text body (no `datetime-local` row, status 400 not 422).

- [ ] **Step 3: Rewrite the validation + success branches**

In `web/handlers.go`, replace the body of `updateTime` (L924-972) with:

```go
// updateTime saves changes to started_at and ended_at on a time record and
// re-renders the row with feedback: 200 + "Saved ✓" on success, 422 with an
// inline error (preserving submitted values) on validation failure, 500 with a
// generic inline error on a DB failure.
func (h *handlers) updateTime(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxFormBodyBytes)

	userID := userIDFromRequest(r)

	timeID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		http.NotFound(w, r)

		return
	}

	loc := locFromRequest(r)

	startedAt := parseFormDateTime(r.FormValue("started_at"), loc)
	endedAt := parseFormDateTime(r.FormValue("ended_at"), loc)

	if startedAt == nil {
		h.renderStatus(w, r, http.StatusUnprocessableEntity, "time_row.html", pageData{
			Time:  &tickets.Time{ID: timeID, StartedAt: startedAt, EndedAt: endedAt},
			Error: "started_at is required",
		})

		return
	}

	if endedAt != nil && !endedAt.After(*startedAt) {
		h.renderStatus(w, r, http.StatusUnprocessableEntity, "time_row.html", pageData{
			Time:  &tickets.Time{ID: timeID, StartedAt: startedAt, EndedAt: endedAt},
			Error: "ended_at must be after started_at",
		})

		return
	}

	updated, err := tickets.UpdateTime(r.Context(), userID, &tickets.Time{
		ID:        timeID,
		StartedAt: startedAt,
		EndedAt:   endedAt,
	})
	if err != nil {
		if errors.Is(err, tickets.ErrNotFound) {
			http.NotFound(w, r)

			return
		}

		slog.ErrorContext(r.Context(), "updating time", "error", err)
		h.renderStatus(w, r, http.StatusInternalServerError, "time_row.html", pageData{
			Time:  &tickets.Time{ID: timeID, StartedAt: startedAt, EndedAt: endedAt},
			Error: "Couldn't save — try again",
		})

		return
	}

	h.render(w, r, "time_row.html", pageData{Time: updated, Saved: true})
}
```

Notes:
- The DB-error branch now logs inline via `slog.ErrorContext` (the codebase requires context-aware slog) and renders feedback instead of calling `h.serverError`. Confirm `slog` is already imported in `web/handlers.go` (it is — `serverError` uses `slog.Error`); switch to `slog.ErrorContext(r.Context(), …)` here to satisfy the context-logging convention.
- On validation failure with an unparseable/empty `started_at`, the row renders with whatever parsed (the offending field blank) so the user re-enters it; `ended_at` is preserved when it parsed.

- [ ] **Step 4: Run tests to verify they pass**

Run: `just test -run TestUpdateTime ./web/`
Expected: PASS (both 422 tests).

- [ ] **Step 5: Run the full web package**

Run: `just test ./web/`
Expected: PASS.

- [ ] **Step 6: Commit**

```bash
git add web/handlers.go web/handlers_time_internal_test.go
git commit -m "feat(web): inline 422 validation + success feedback for updateTime"
```

---

## Task 6: `createTime` — success marker

**Files:**
- Modify: `web/handlers.go` func `createTime` (success render at L921)

The success path needs the DB, so it is verified manually (Task 7); the one-line change reuses the `time_row.html` `Saved` rendering already covered by Task 2's template tests.

- [ ] **Step 1: Add the success marker**

In `web/handlers.go`, change the final line of `createTime` (L921) from:

```go
	h.render(w, r, "time_row.html", pageData{Time: created})
```

to:

```go
	h.render(w, r, "time_row.html", pageData{Time: created, Saved: true})
```

Leave the DB-error branch (`h.serverError`) unchanged: a failed *create* has no existing row to attach inline feedback to (per the spec's narrowed decision).

- [ ] **Step 2: Verify the package builds and tests pass**

Run: `just test ./web/`
Expected: PASS.

- [ ] **Step 3: Commit**

```bash
git add web/handlers.go
git commit -m "feat(web): show Saved marker when adding a time"
```

---

## Task 7: Full verification (lint, format, manual)

**Files:** none (verification only)

- [ ] **Step 1: Format**

Run: `just format`
Expected: no diff, or only gofumpt/goimports-normalized changes. If files change, review and `git commit -am "style: gofumpt"`.

- [ ] **Step 2: Lint (all)**

Run: `just lint`
Expected: PASS — golangci-lint **and** nilaway clean. Fix any findings (e.g. an unused import in the new test file) and re-run.

- [ ] **Step 3: Full test suite with race**

Run: `just test`
Expected: PASS (`go test -race ./...`).

- [ ] **Step 4: Manual smoke test (covers the DB-touching paths and the CSS/JS)**

Start the stack and exercise the UI (the success/DB-error handler branches and the visual feedback are not unit-tested):

Run: `just dev` (Postgres + migrate + server with hot-reload), then in a browser:
- Open a ticket's edit screen with at least one Time (`just seed` provides data).
- Edit a start/end and click **Save** → confirm the button disables and "Saving…" shows briefly, then "Saved ✓" appears and fades after ~2s.
- Set end before start and Save → confirm the inline red error appears in the row, the entered values are preserved, and the row stays editable (Network tab shows **422**).
- Click **Add Time** → confirm a new row prepends with the "Saved ✓" marker.

Expected: all three behaviors as described.

- [ ] **Step 5: Final commit (if format/lint produced changes)**

```bash
git add -A
git commit -m "chore: format and lint fixes for time-edit feedback"
```

---

## Self-Review Notes

- **Spec coverage:** in-flight (Task 2 `hx-disabled-elt` + `htmx-indicator`, CSS Task 3), success marker + fade (Tasks 2/3/6), inline 422 errors with preserved values (Task 5), global error-swap hook (Task 4), 400→422 change (Task 5), `createTime` success only / no create-error UI (Task 6), tests + lint/format (all tasks + Task 7). Delete left untouched (out of scope) — no task, by design.
- **Status helper:** `renderStatus` defined in Task 1 is used by Task 5; `render` delegates to it, so all prior callers keep 200 behavior.
- **Type/name consistency:** `pageData.Saved` (bool) and `pageData.Error` (string, pre-existing) are used identically in the template (Task 2) and handlers (Tasks 5/6). `renderStatus(w, r, status, name, data)` signature matches between definition (Task 1) and calls (Task 5).
- **Known DB-gated gaps:** handler-level success (200 + Saved) and DB-error (500 inline) branches of `updateTime`, and `createTime` success, are exercised only in the Task 7 manual smoke test, since the unit tests run without Postgres. This is called out rather than faked.
