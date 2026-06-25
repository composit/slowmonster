# Time Start/End Edit Feedback — Design

## Overview

On the edit-ticket screen (`/tickets/{id}/edit`), each logged **Time** renders
as an inline row (`time_row.html`) with `started_at` / `ended_at`
`datetime-local` inputs and a **Save** button wired with HTMX. Today, saving
gives the user **no feedback**: the request is invisible while in flight, a
successful save swaps in a visually identical row (so nothing appears to
happen), and validation/server errors return non-2xx responses that HTMX
**silently discards by default**.

This change adds **inline, row-local feedback** for both moments the user
mentioned — that the request was *sent* (in-flight) and that it *succeeded* (or
failed):

- An in-flight "Saving…" indicator while the POST is outstanding, with the
  Save button disabled.
- A transient "Saved ✓" marker on success that auto-fades (pure CSS).
- An inline error message on validation/server failure, with the user's typed
  values preserved.

The same treatment is applied to the **Add Time** action (`createTime`) for
consistency (see Scope).

## Motivation

The edit screen is where users make manual corrections to time records (a
forgotten stop, a fat-fingered start). Without confirmation, a user can't tell
whether their correction took effect, and an invalid edit (e.g. end before
start) appears to do nothing at all — the request fails with HTTP 400 but HTMX
shows nothing. This erodes trust in the screen and invites duplicate clicks.

## Scope

In scope:

- In-flight, success, and error feedback for editing a Time's `started_at` /
  `ended_at` via the row **Save** button (`POST /times/{id}`, `updateTime`).
- The same feedback for **Add Time** (`POST /tickets/{id}/times`,
  `createTime`).
- One global HTMX `beforeSwap` hook so error responses (422/500) are swapped in
  instead of discarded.
- Reusing the existing `.error` CSS; adding minimal CSS for the in-flight and
  success markers.
- Updating affected handler tests in `web/handlers_internal_test.go`.

Out of scope:

- **Delete** feedback — `deleteTime` returns 204 and the row visibly vanishes,
  which is already adequate feedback.
- Amount-row feedback (`createAmount` / `updateAmount`). The same pattern would
  apply later if wanted, but is not part of this change.
- A global toast/snackbar/notification system. (User chose inline over global.)
- Client-side validation. Validation stays server-side; we only surface its
  result.

## Assumptions (please confirm at spec review)

These reflect the "yes" given during brainstorming; flagged so they can be
corrected:

1. **`createTime` is folded in** for consistency, not just `updateTime`.
2. **Validation failures change from HTTP 400 → 422** (Unprocessable Entity),
   which reads more correctly and is the status the global `beforeSwap` hook
   will allow-list for swapping. Server errors stay **500**.

## Current behavior (baseline)

`web/templates/time_row.html`:

```html
<div class="row time-row" id="time-{{.Time.ID}}">
  <input type="datetime-local" name="started_at" value="..." aria-label="Start">
  <input type="datetime-local" name="ended_at"   value="..." aria-label="End (blank = running)">
  <button type="button" class="button small"
    hx-post="/times/{{.Time.ID}}" hx-include="closest .row"
    hx-target="#time-{{.Time.ID}}" hx-swap="outerHTML">Save</button>
  <button type="button" class="button danger small"
    hx-delete="/times/{{.Time.ID}}" hx-target="#time-{{.Time.ID}}"
    hx-swap="outerHTML">Delete</button>
</div>
```

`web/handlers.go`:

- `updateTime` (≈L926): on bad input calls
  `http.Error(w, "...", http.StatusBadRequest)`; on success
  `h.render(w, r, "time_row.html", pageData{Time: updated})` (status 200).
- `createTime` (≈L892): on success renders the new row (status 200); DB failure
  → `serverError` (500).
- `render` / `renderWithLoc` always emit **200** (body written via
  `ExecuteTemplate`). There is no existing path that renders a template body at
  a non-2xx status.

HTMX is loaded in `layout.html` (`htmx.org@2.0.4`) and already has a
`htmx:configRequest` listener for CSRF. By default HTMX does **not** swap
responses with non-2xx status — this is the root cause of silent errors.

## Design

### 1. Template: `time_row.html`

The row gains a feedback slot and an in-flight indicator, and the Save button
gains a disable-while-in-flight attribute. The template reads two new optional
`pageData` fields (see §4): `Error string` (already exists) and `Saved bool`.

```html
{{define "time_row.html"}}
<div class="row time-row" id="time-{{.Time.ID}}">
  <input type="datetime-local" name="started_at"
    value="{{formatDateTimeInput .Time.StartedAt}}" aria-label="Start">
  <input type="datetime-local" name="ended_at"
    value="{{formatDateTimeInput .Time.EndedAt}}" aria-label="End (blank = running)">
  <button type="button" class="button small"
    hx-post="/times/{{.Time.ID}}" hx-include="closest .row"
    hx-target="#time-{{.Time.ID}}" hx-swap="outerHTML"
    hx-disabled-elt="this">
    Save
  </button>
  <span class="htmx-indicator time-saving" aria-live="polite">Saving…</span>
  <button type="button" class="button danger small"
    hx-delete="/times/{{.Time.ID}}" hx-target="#time-{{.Time.ID}}"
    hx-swap="outerHTML">Delete</button>

  {{if .Error}}
    <span class="error time-feedback" role="alert">{{.Error}}</span>
  {{else if .Saved}}
    <span class="save-ok time-feedback" role="status">Saved ✓</span>
  {{end}}
</div>
{{end}}
```

Notes:

- `hx-disabled-elt="this"` (HTMX 2.x) disables the Save button for the duration
  of the request — immediate "request sent" signal and double-submit guard.
- `.htmx-indicator` is toggled by HTMX automatically (hidden at rest, shown
  while the initiating element has `.htmx-request`). No `hx-indicator` wiring
  needed because the indicator is a sibling of the initiating button inside the
  swapped row; if scoping proves necessary, add `hx-indicator=".time-saving"`
  to the button.
- The feedback span is part of the **swapped-in** row, so it appears exactly
  when the new row replaces the old one. On the next interaction the row
  re-renders without `Saved`, clearing it.

### 2. CSS (`web/static/style.css`)

Reuse existing `.error`. Add:

```css
.time-saving { font-size: var(--fs-sm); color: var(--color-muted); }

/* Auto-fading success marker — hold, then fade. No JS/timers. */
.save-ok {
  font-size: var(--fs-sm);
  color: var(--color-success, #3ba55d);
  animation: saveOkFade 2s ease forwards;
}
@keyframes saveOkFade {
  0%, 70% { opacity: 1; }
  100%    { opacity: 0; }
}
```

(If `--color-success` is not defined, add it alongside the existing color
tokens.) Reduced-motion users still get the text; the fade is cosmetic.

### 3. Global error-swap hook (`web/templates/layout.html`)

One listener, added next to the existing `htmx:configRequest` handler, lets the
targeted element receive error-response bodies so the inline `.error` renders:

```js
document.body.addEventListener('htmx:beforeSwap', function (e) {
  if (e.detail.xhr.status === 422 || e.detail.xhr.status === 500) {
    e.detail.shouldSwap = true;
    e.detail.isError = false; // suppress console error noise; we handle it inline
  }
});
```

This is intentionally narrow: only 422 and 500 are opted in, and only the
configured `hx-target` is swapped. Other non-2xx responses keep HTMX's default
(no swap).

### 4. Handler changes (`web/handlers.go`)

**New `pageData` field:** add `Saved bool` (the `Error string` field already
exists). Set `Saved: true` on successful row re-renders.

**Status-aware render:** add a thin helper so a template body can be written at
a chosen status, since `render` currently hard-codes 200:

```go
func (h *handlers) renderStatus(w http.ResponseWriter, r *http.Request,
    status int, name string, data pageData) {
  // ensure CSRF / cookies are set first, then:
  w.WriteHeader(status)
  h.render(w, r, name, data) // render must not WriteHeader again
}
```

Implementation detail: any header/cookie mutation (CSRF cookie via
`ensureCSRFTokenForReq`) must happen **before** `WriteHeader`. Factor `render`
so the success (200) path is unchanged and the error path routes through
`renderStatus`. Keep the change minimal — do not disturb other `render`
callers.

**`updateTime`:**

- On success: `h.render(... pageData{Time: updated, Saved: true})`.
- On validation failure (missing `started_at`, or `ended_at` not after
  `started_at`): re-render the **same row** at **422** with an inline `Error`,
  preserving the user's submitted values so nothing is lost. Because the
  invalid input may be unparseable/empty, build the `Time` passed to the
  template from what we can (the time ID is known from the path; populate
  `StartedAt`/`EndedAt` from the successfully-parsed values, leaving the
  offending field blank — the user re-enters it). The error text is the same
  message as today ("started_at is required" / "ended_at must be after
  started_at").
- On `tickets.UpdateTime` DB error that is **not** `ErrNotFound`: re-render the
  row at **500** with a generic inline error ("Couldn't save — try again").
  `ErrNotFound` keeps returning `http.NotFound` (the row no longer exists; a
  404 here is correct and rare).

**`createTime`:**

- On success: render the new row with `Saved: true` (it already prepends a
  visible row; the marker confirms it).
- On DB error: currently `serverError` (plain 500). For consistency, render an
  error indicator. Because there is no existing row to target for a failed
  *create*, this is lower value; acceptable to keep `serverError` here and note
  it. **Decision:** keep `createTime`'s failure path as-is (`serverError`) —
  the success-marker change is the substantive part; a failed create has no row
  to attach inline feedback to. (This narrows assumption #1 slightly: success
  feedback for create, but no bespoke inline create-error UI.)

### 5. Data flow

```
User edits inputs, clicks Save
  → HTMX POST /times/{id}; Save button disabled; "Saving…" shown
  → updateTime:
      valid   → UpdateTime → render row (200, Saved ✓)        → swap → fade
      invalid → render row (422, .error, values preserved)    → beforeSwap allows → swap
      db err  → render row (500, generic .error)              → beforeSwap allows → swap
  → button re-enabled with swapped-in row; indicator hidden
```

## Testing

`web/handlers_internal_test.go` (table-driven, httptest):

- `updateTime` success: asserts **200**, body contains `Saved ✓`, and updated
  values.
- `updateTime` missing `started_at`: asserts **422** (changed from 400), body
  contains the error message **and** still renders an editable row (regression
  guard against reverting to bare `http.Error`).
- `updateTime` end-before-start: asserts **422**, body contains
  "ended_at must be after started_at" and preserves submitted values.
- `updateTime` not-found: asserts **404** (unchanged).
- `createTime` success: asserts row body contains `Saved ✓`.
- Template render: a focused test (mirroring the existing
  `*_render_internal_test.go` files) that `time_row.html` renders `Saving…`,
  `hx-disabled-elt`, and conditionally the `.error` / `.save-ok` spans.

Run with `just test` (`go test -race ./...`); lint with `just lint`
(golangci-lint + nilaway); format with `just format`.

## Risks / notes

- **Status-code change (400→422):** any external/automated client asserting 400
  on bad time input would see 422. The web UI is the only consumer of these
  HTML-returning endpoints (the gRPC API is separate), so blast radius is the
  web tests only.
- **`render` refactor:** must preserve the exact current 200 behavior for all
  other callers; the only new capability is choosing a status. Keep the diff
  surgical and covered by existing render tests.
- **HTMX feature versions:** `hx-disabled-elt` and `htmx:beforeSwap` /
  `shouldSwap` are all supported in the pinned `htmx.org@2.0.4`.
