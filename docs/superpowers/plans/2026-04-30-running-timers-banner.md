# Running Timers Banner Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add a running-timers banner that appears at the top of every authenticated full-page in the web UI, with a link to each running ticket and an inline Stop button.

**Architecture:** A new `running_banner` partial template, rendered as the first child of `<main>` on every authenticated page template. `pageData` gains a `RunningTimers []tickets.Time` field that `handlers.render` populates by calling the existing `tickets.GetTimesByUserID` query with `OmitEnded: true`. The banner's Stop button posts to the existing `POST /tickets/{id}/stop` endpoint, which branches on the `HX-Target` request header to either re-render `running_banner` or the existing `timer_controls.html`.

**Tech Stack:** Go (`html/template`, `embed.FS`), HTMX, plain CSS, PostgreSQL via pgx (no schema changes).

**Spec:** `docs/superpowers/specs/2026-04-30-running-timers-banner-design.md`

**Testing strategy note:** The web package's existing tests do not hit a database (`handlers_test.go` explicitly defers DB-backed tests with a `NOTE: ... DB integration test infrastructure that does not yet exist` comment). This plan follows that pattern: it tests the `running_banner` template directly via `renderWithLoc` (like `TestRenderWithLocAppliesUserTimezone` does), and documents the end-to-end DB-backed checks (banner appears on `/`, banner absent when no timers, etc.) as deferred until DB integration infra exists. No new test infrastructure is introduced by this plan.

---

## File Structure

**Create:**
- `web/templates/running_banner.html` — the banner partial template
- (`docs/superpowers/plans/2026-04-30-running-timers-banner.md` — this file)

**Modify:**
- `web/handlers.go` — add `RunningTimers` to `pageData`, populate in `render`, branch in `stopTimer`, remove `currentTimers` handler
- `web/server.go` — remove `GET /current` route
- `web/templates/ticket_list_page.html` — include banner partial
- `web/templates/ticket_detail_page.html` — include banner partial
- `web/templates/ticket_form.html` — include banner partial
- `web/static/style.css` — banner styling
- `web/funcs_test.go` — new template-rendering tests

**Delete:**
- `web/templates/current_timers.html`

---

## Task 1: Add RunningTimers field to pageData

**Files:**
- Modify: `web/handlers.go` (the `pageData` struct around line 31-46)

- [ ] **Step 1: Add the field**

Edit `web/handlers.go`. Find the `pageData` struct:

```go
type pageData struct {
	Title         string
	Ticket        *tickets.Ticket
	Tickets       []tickets.Ticket
	Times         []tickets.Time
	Amounts       []tickets.Amount
	Time          *tickets.Time
	Amount        *tickets.Amount
	Breadcrumbs   []tickets.Ticket
	ParentID      string
	RunningTime   *tickets.Time
	Error         string
	TimezoneName  string
	TimezoneIsSet bool
	IANAZones     []string
}
```

Add `RunningTimers []tickets.Time` directly after the existing `RunningTime *tickets.Time` line:

```go
type pageData struct {
	Title         string
	Ticket        *tickets.Ticket
	Tickets       []tickets.Ticket
	Times         []tickets.Time
	Amounts       []tickets.Amount
	Time          *tickets.Time
	Amount        *tickets.Amount
	Breadcrumbs   []tickets.Ticket
	ParentID      string
	RunningTime   *tickets.Time
	RunningTimers []tickets.Time
	Error         string
	TimezoneName  string
	TimezoneIsSet bool
	IANAZones     []string
}
```

- [ ] **Step 2: Verify it builds**

Run: `cd /src && go build ./web/...`
Expected: no output (success).

- [ ] **Step 3: Commit**

```bash
git -C /src add web/handlers.go
git -C /src -c include.path=$HOME/.config/codetyper/gitconfig commit -m "feat(web): add RunningTimers slice to pageData"
```

---

## Task 2: Create the running_banner template (TDD via template test)

**Files:**
- Create: `web/templates/running_banner.html`
- Modify: `web/funcs_test.go` (add tests at the end of the file)

- [ ] **Step 1: Write the failing test for an empty banner (no running timers)**

Open `web/funcs_test.go` and add this test at the end of the file (after `TestRenderWithLocAutoDetectScriptToggle`):

```go
func TestRunningBannerEmptyRendersNothing(t *testing.T) {
	t.Parallel()

	tmpl := template.Must(template.New("").Funcs(templateFuncs()).
		ParseFS(templateFS, "templates/running_banner.html"))

	h := &handlers{tmpl: tmpl}

	rr := httptest.NewRecorder()
	h.renderWithLoc(rr, "running_banner", pageData{RunningTimers: nil}, time.UTC, true)

	if got := strings.TrimSpace(rr.Body.String()); got != "" {
		t.Fatalf("running_banner with no timers = %q, want empty", got)
	}
}
```

- [ ] **Step 2: Run the test to verify it fails**

Run: `cd /src && go test -race ./web/ -run TestRunningBannerEmptyRendersNothing -v`
Expected: FAIL — template parse error like `pattern matches no files: templates/running_banner.html` (because the file doesn't exist yet).

- [ ] **Step 3: Create the template file**

Write `web/templates/running_banner.html`:

```
{{define "running_banner"}}
{{if .RunningTimers}}
<aside id="running-banner" class="running-banner">
  {{range .RunningTimers}}
  <div class="running-banner-row">
    <a href="/tickets/{{.TicketID}}" class="running-banner-link">{{.Description}}</a>
    <span class="running-banner-since">since {{formatDateTime .StartedAt}}</span>
    <button hx-post="/tickets/{{.TicketID}}/stop"
            hx-target="#running-banner"
            hx-swap="outerHTML"
            class="button danger small">Stop</button>
  </div>
  {{end}}
</aside>
{{end}}
{{end}}
```

- [ ] **Step 4: Run the empty-banner test to verify it passes**

Run: `cd /src && go test -race ./web/ -run TestRunningBannerEmptyRendersNothing -v`
Expected: PASS.

- [ ] **Step 5: Write the failing test for a populated banner**

Append to `web/funcs_test.go`:

```go
func TestRunningBannerPopulatedRendersRows(t *testing.T) {
	t.Parallel()

	tmpl := template.Must(template.New("").Funcs(templateFuncs()).
		ParseFS(templateFS, "templates/running_banner.html"))

	h := &handlers{tmpl: tmpl}

	startA := time.Date(2026, 4, 30, 14, 0, 0, 0, time.UTC)
	startB := time.Date(2026, 4, 30, 15, 30, 0, 0, time.UTC)
	ticketA := uuid.New()
	ticketB := uuid.New()

	data := pageData{RunningTimers: []tickets.Time{
		{ID: uuid.New(), TicketID: ticketA, Description: "Write design doc", StartedAt: &startA},
		{ID: uuid.New(), TicketID: ticketB, Description: "Review PR", StartedAt: &startB},
	}}

	rr := httptest.NewRecorder()
	h.renderWithLoc(rr, "running_banner", data, time.UTC, true)

	body := rr.Body.String()

	wantSubs := []string{
		`id="running-banner"`,
		`href="/tickets/` + ticketA.String() + `"`,
		`href="/tickets/` + ticketB.String() + `"`,
		`Write design doc`,
		`Review PR`,
		`since Apr 30, 2026 2:00 PM`,
		`since Apr 30, 2026 3:30 PM`,
		`hx-post="/tickets/` + ticketA.String() + `/stop"`,
		`hx-target="#running-banner"`,
		`>Stop</button>`,
	}

	for _, s := range wantSubs {
		if !strings.Contains(body, s) {
			t.Errorf("running_banner body missing %q\nbody:\n%s", s, body)
		}
	}
}
```

The `uuid` import is already in `handlers_test.go`; confirm `funcs_test.go` has it. If not, add `"github.com/google/uuid"` to the import block.

- [ ] **Step 6: Run the populated-banner test to verify it passes**

Run: `cd /src && go test -race ./web/ -run TestRunningBannerPopulatedRendersRows -v`
Expected: PASS.

- [ ] **Step 7: Run the whole web test suite to confirm nothing regressed**

Run: `cd /src && go test -race ./web/...`
Expected: PASS for all tests.

- [ ] **Step 8: Commit**

```bash
git -C /src add web/templates/running_banner.html web/funcs_test.go
git -C /src -c include.path=$HOME/.config/codetyper/gitconfig commit -m "feat(web): add running_banner partial template"
```

---

## Task 3: Populate RunningTimers in handlers.render

**Files:**
- Modify: `web/handlers.go` — extend the `render` method around line 559-568

- [ ] **Step 1: Read the current render method**

The current `render` method:

```go
func (h *handlers) render(w http.ResponseWriter, r *http.Request, name string, data pageData) {
	loc, _ := r.Context().Value(keys.Timezone{}).(*time.Location)
	if loc == nil {
		loc = time.UTC
	}

	isSet, _ := r.Context().Value(keys.TimezoneIsSet{}).(bool)

	h.renderWithLoc(w, name, data, loc, isSet)
}
```

- [ ] **Step 2: Update render to populate RunningTimers**

Replace the existing `render` method with:

```go
func (h *handlers) render(w http.ResponseWriter, r *http.Request, name string, data pageData) {
	loc, _ := r.Context().Value(keys.Timezone{}).(*time.Location)
	if loc == nil {
		loc = time.UTC
	}

	isSet, _ := r.Context().Value(keys.TimezoneIsSet{}).(bool)

	if userID, ok := r.Context().Value(keys.UserID{}).(uuid.UUID); ok {
		data.RunningTimers = loadRunningTimers(r.Context(), userID)
	}

	h.renderWithLoc(w, name, data, loc, isSet)
}
```

Note: this uses the safe two-value form of the type assertion (`, ok`) so unauthenticated callers don't panic.

- [ ] **Step 3: Add the loadRunningTimers helper near the bottom of handlers.go**

Insert this function near the other unexported helpers — for instance, immediately after `getRunningTime` (around line 660-678):

```go
// loadRunningTimers returns the user's currently running timers (no ended_at),
// sorted oldest-first by started_at so the longest-running timer appears at
// the top of the banner. Errors are logged and swallowed: a stale or missing
// banner must not 500 the underlying page.
func loadRunningTimers(ctx context.Context, userID uuid.UUID) []tickets.Time {
	times, err := tickets.GetTimesByUserID(ctx, userID, &tickets.TimeQuery{
		UserID:    userID,
		OmitEnded: true,
	})
	if err != nil {
		slog.Warn("loading running timers", "user_id", userID, "error", err)
		return nil
	}

	sort.Slice(times, func(i, j int) bool {
		return startedAtOrZero(&times[i]).Before(startedAtOrZero(&times[j]))
	})

	return times
}
```

The required imports (`context`, `log/slog`, `sort`, `uuid`, `tickets`) are already in `web/handlers.go`. No new imports needed.

- [ ] **Step 4: Run the full web test suite**

Run: `cd /src && go test -race ./web/...`
Expected: PASS. (Existing tests do not exercise this code path; they should not break.)

- [ ] **Step 5: Run go vet and build to catch anything else**

Run: `cd /src && go vet ./web/... && go build ./...`
Expected: no output.

- [ ] **Step 6: Commit**

```bash
git -C /src add web/handlers.go
git -C /src -c include.path=$HOME/.config/codetyper/gitconfig commit -m "feat(web): populate RunningTimers in render for authenticated requests"
```

---

## Task 4: Include the banner partial in every authenticated full-page template

**Files:**
- Modify: `web/templates/ticket_list_page.html`
- Modify: `web/templates/ticket_detail_page.html`
- Modify: `web/templates/ticket_form.html`

(`current_timers.html` is **not** modified — it's removed in Task 7. `login.html` is not modified — pre-auth surface.)

- [ ] **Step 1: Add banner to ticket_list_page.html**

Edit `web/templates/ticket_list_page.html`. Replace:

```
  <main>
    <div class="page-header">
      <h1>Tickets</h1>
      <a href="/tickets/new" class="button">New Ticket</a>
    </div>
    {{template "ticket_list" .}}
  </main>
```

with:

```
  <main>
    {{template "running_banner" .}}
    <div class="page-header">
      <h1>Tickets</h1>
      <a href="/tickets/new" class="button">New Ticket</a>
    </div>
    {{template "ticket_list" .}}
  </main>
```

- [ ] **Step 2: Add banner to ticket_detail_page.html**

Edit `web/templates/ticket_detail_page.html`. Replace:

```
  <main>
    {{template "ticket_detail_partial.html" .}}
  </main>
```

with:

```
  <main>
    {{template "running_banner" .}}
    {{template "ticket_detail_partial.html" .}}
  </main>
```

- [ ] **Step 3: Add banner to ticket_form.html**

Edit `web/templates/ticket_form.html`. Replace:

```
  <main>
    <div class="page-header">
```

with:

```
  <main>
    {{template "running_banner" .}}
    <div class="page-header">
```

(There's only one `<div class="page-header">` immediately after `<main>` in this file, so the replacement is unique.)

- [ ] **Step 4: Verify all three templates parse**

Run: `cd /src && go test -race ./web/...`
Expected: PASS. Server template parsing happens via `template.ParseFS` in `NewServer`, and the test suite exercises template parsing via `templateFuncs()` calls. A malformed template will surface as a test failure.

If you want a stronger smoke check, add this temporary one-shot test (do **not** commit it):

```go
func TestParseAllTemplates(t *testing.T) {
	t.Parallel()
	_, err := template.New("").Funcs(templateFuncs()).
		ParseFS(templateFS, "templates/*.html")
	if err != nil {
		t.Fatalf("ParseFS: %v", err)
	}
}
```

Run, confirm pass, then delete it.

- [ ] **Step 5: Commit**

```bash
git -C /src add web/templates/ticket_list_page.html web/templates/ticket_detail_page.html web/templates/ticket_form.html
git -C /src -c include.path=$HOME/.config/codetyper/gitconfig commit -m "feat(web): include running_banner partial on authenticated full pages"
```

---

## Task 5: Add CSS for the banner

**Files:**
- Modify: `web/static/style.css`

- [ ] **Step 1: Append the banner styles**

Add the following CSS to the end of `web/static/style.css`:

```css
/* Running timers banner — top of every authenticated full page */
.running-banner {
  margin: 0 0 1rem;
  padding: 0.5rem 0.75rem;
  background: var(--color-running);
  border: 1px solid var(--color-border);
  border-radius: var(--radius);
  display: flex;
  flex-direction: column;
  gap: 0.5rem;
}

.running-banner-row {
  display: flex;
  align-items: center;
  gap: 0.75rem;
}

.running-banner-link {
  flex: 1;
  color: var(--color-text);
  text-decoration: none;
  font-weight: 500;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.running-banner-link:hover {
  text-decoration: underline;
}

.running-banner-since {
  color: var(--color-muted);
  font-size: 0.9rem;
  white-space: nowrap;
}
```

The `.button.danger.small` class on the Stop button is already styled by existing rules — no new button CSS needed.

- [ ] **Step 2: Visual sanity check (optional, requires dev env)**

If `just dev` is available and you want to look at the result:

Run: `cd /src && just dev` (or open the running app)
Expected: The banner styling matches the dark-theme palette already in use.

This step is optional — the change is purely additive CSS and cannot break any existing test.

- [ ] **Step 3: Commit**

```bash
git -C /src add web/static/style.css
git -C /src -c include.path=$HOME/.config/codetyper/gitconfig commit -m "style(web): styling for running timers banner"
```

---

## Task 6: Branch stopTimer on HX-Target to re-render the banner

**Files:**
- Modify: `web/handlers.go` — the `stopTimer` method around line 455-505

- [ ] **Step 1: Read the current stopTimer**

The handler today, after stopping the timer, does:

```go
	if isHTMX(r) {
		ticket, ticketErr := tickets.GetTicketByID(r.Context(), userID, ticketID)
		if ticketErr != nil {
			h.serverError(w, "fetching ticket after timer stop", ticketErr)
			return
		}

		h.render(w, r, "timer_controls.html", pageData{Ticket: ticket})

		return
	}

	http.Redirect(w, r, "/tickets/"+ticketID.String(), http.StatusSeeOther)
}
```

There are two HTMX branches in this handler — one inside the `running == nil` early-return path (around line 466-475), and one after a successful stop (around line 492-502). Both render `timer_controls.html`.

- [ ] **Step 2: Update the post-stop HTMX branch**

Replace the post-stop HTMX block (around lines 492-502, beginning `if isHTMX(r) {` after `_, err = tickets.UpdateTime(...)`) with:

```go
	if isHTMX(r) {
		if r.Header.Get("HX-Target") == "running-banner" {
			h.render(w, r, "running_banner", pageData{})

			return
		}

		ticket, ticketErr := tickets.GetTicketByID(r.Context(), userID, ticketID)
		if ticketErr != nil {
			h.serverError(w, "fetching ticket after timer stop", ticketErr)
			return
		}

		h.render(w, r, "timer_controls.html", pageData{Ticket: ticket})

		return
	}
```

- [ ] **Step 3: Update the no-running-timer HTMX branch**

Replace the early-return HTMX block (around lines 466-475, inside `if running == nil {`) with:

```go
		if isHTMX(r) {
			if r.Header.Get("HX-Target") == "running-banner" {
				h.render(w, r, "running_banner", pageData{})

				return
			}

			ticket, ticketErr := tickets.GetTicketByID(r.Context(), userID, ticketID)
			if ticketErr != nil {
				h.serverError(w, "fetching ticket", ticketErr)
				return
			}

			h.render(w, r, "timer_controls.html", pageData{Ticket: ticket})

			return
		}
```

Both branches pass an empty `pageData{}` because `handlers.render` is responsible for fetching the running timers itself (see Task 3) — the call is "render the banner with current state."

- [ ] **Step 4: Build and run the full web test suite**

Run: `cd /src && go test -race ./web/...`
Expected: PASS. The existing handler tests do not POST to `/tickets/{id}/stop`, so they are not affected.

- [ ] **Step 5: Commit**

```bash
git -C /src add web/handlers.go
git -C /src -c include.path=$HOME/.config/codetyper/gitconfig commit -m "feat(web): stopTimer re-renders running_banner when targeted by banner Stop"
```

---

## Task 7: Remove the placeholder /current page

**Files:**
- Modify: `web/server.go` — remove the route registration
- Modify: `web/handlers.go` — remove the `currentTimers` handler
- Delete: `web/templates/current_timers.html`

- [ ] **Step 1: Remove the route from server.go**

Edit `web/server.go`. Delete this line (around line 73):

```go
	mux.Handle("GET /current", h.requireAuth(http.HandlerFunc(h.currentTimers)))
```

- [ ] **Step 2: Remove the currentTimers handler from handlers.go**

Edit `web/handlers.go`. Delete the entire `currentTimers` function (around lines 507-524):

```go
// currentTimers shows all running timers.
func (h *handlers) currentTimers(w http.ResponseWriter, r *http.Request) {
	userID := userIDFromRequest(r)

	query := &tickets.TimeQuery{
		UserID:    userID,
		OmitEnded: true,
	}

	times, err := tickets.GetTimesByUserID(r.Context(), userID, query)
	if err != nil {
		h.serverError(w, "loading current timers", err)
		return
	}

	_ = times // TODO: render current timers template
	h.render(w, r, "current_timers.html", pageData{Title: "Running Timers"})
}
```

- [ ] **Step 3: Delete the template file**

Run: `git -C /src rm web/templates/current_timers.html`
Expected: `rm 'web/templates/current_timers.html'`

- [ ] **Step 4: Verify no other references exist**

Run: `cd /src && grep -rn "current_timers\|currentTimers\|/current" web/ docs/`
Expected: only matches inside `docs/superpowers/` history (specs/plans referencing the deletion); no live source references.

If any source file (under `web/`) still references the removed name, fix or remove that reference before continuing.

- [ ] **Step 5: Build, vet, and test**

Run: `cd /src && go build ./... && go vet ./... && go test -race ./web/...`
Expected: PASS, no warnings.

- [ ] **Step 6: Commit**

```bash
git -C /src add web/server.go web/handlers.go web/templates/current_timers.html
git -C /src -c include.path=$HOME/.config/codetyper/gitconfig commit -m "refactor(web): remove placeholder /current page in favor of banner"
```

---

## Task 8: Final verification

- [ ] **Step 1: Run the full test suite**

Run: `cd /src && go test -race ./...`
Expected: PASS for all packages.

- [ ] **Step 2: Run linters**

Run: `cd /src && just lint`
Expected: no errors. (If `just` is unavailable, run `go tool golangci-lint run --config ~/.config/golangci-lint/golangci-lint.yml --timeout 5m` and `go tool nilaway ./...` directly.)

- [ ] **Step 3: Confirm the commit history is clean**

Run: `git -C /src log --oneline main^..HEAD`
Expected: 7 commits matching the per-task commits above (one per Task 1-7), plus possibly merge/setup commits if you started from a worktree.

- [ ] **Step 4: Hand off**

The implementation is complete. Verification of the rendered banner against a real database (the deferred end-to-end tests from the spec) requires DB integration test infrastructure that does not yet exist in this codebase; that work is tracked separately and is out of scope for this plan.

---

## Self-Review

**1. Spec coverage**

| Spec section / requirement | Plan task |
|---|---|
| `RunningTimers []tickets.Time` field on `pageData` | Task 1 |
| `running_banner` template with link, since-text, Stop button | Task 2 |
| Empty banner (no element) when no timers | Task 2 (test 1) |
| `handlers.render` populates `RunningTimers`, sorted oldest-first | Task 3 |
| Defensive: skip query when no userID on context | Task 3 (safe `, ok` assertion) |
| Failure mode: query error → log + render without banner | Task 3 (`loadRunningTimers` helper) |
| Banner included on ticket list, ticket detail, ticket form pages | Task 4 |
| Login page not modified | Task 4 (only the three pages above are listed) |
| CSS using `--color-running` | Task 5 |
| Stop button branches stopTimer via `HX-Target` | Task 6 |
| Both HTMX branches in stopTimer covered | Task 6 (Steps 2 + 3) |
| `startTimer` not modified | Confirmed: not in any task |
| Delete `/current` route, handler, `current_timers.html` | Task 7 |
| Verify no remaining references to `/current` or `current_timers` | Task 7 Step 4 |
| Tests at template level via `renderWithLoc` (deferred DB-backed tests) | Task 2 + plan-header testing-strategy note |

No gaps.

**2. Placeholder scan**

Searched the plan for "TBD", "TODO", "appropriate error handling", "implement later", "similar to Task". The only "TODO" appearance is inside the literal code block being deleted in Task 7 Step 2 — that is the existing source-code comment we are removing, not a plan placeholder. None of the other red flags appear.

**3. Type consistency**

- `RunningTimers []tickets.Time` — defined in Task 1, referenced in Tasks 2/3/4/6 with the same name and type.
- `loadRunningTimers(ctx, userID)` returning `[]tickets.Time` — defined and called in Task 3 only.
- Template name `"running_banner"` — used consistently in Task 2 (define), Task 4 (call sites), Task 6 (handler render call).
- HTMX target id `running-banner` (no `#` in the header value, with `#` in the `hx-target` attribute) — consistent across Task 2 (template) and Task 6 (handler check). HTMX strips the `#` when sending `HX-Target`, so `r.Header.Get("HX-Target") == "running-banner"` matches `hx-target="#running-banner"`.
- CSS class names (`running-banner`, `running-banner-row`, `running-banner-link`, `running-banner-since`) — defined in Task 5, used in Task 2.

All consistent.
