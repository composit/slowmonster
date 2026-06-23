# Mobile-First UI Redesign Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Recast the `web/` server-rendered frontend as a mobile-first, native-app-feeling UI (bottom tab bar, sticky header, touch-sized controls) on a refined "Deep Dark" design-token system, with a desktop breakpoint that restores the centered top-nav column.

**Architecture:** Pure CSS overhaul driven by design tokens in `:root` (no new dependencies, no build step), plus minimal `html/template` restructuring. The authenticated chrome lives in two shared template defines — `nav` (sticky header) and `footer` (bottom tab bar + account sheet) — so most pages need no edits. One new `ActiveNav` field on the existing `pageData` struct drives tab highlighting. Drag-reorder keeps SortableJS; the only change is CSS (the drag handle is already in the DOM).

**Tech Stack:** Go `html/template` + `embed.FS`, HTMX 2, SortableJS, hand-written `web/static/style.css`. Tests are Go internal render tests in `package web` using `httptest` + `h.render`. Commands: `just test`, `just lint`, `just dev`.

---

## Conventions for this plan

- All paths are relative to the worktree root `trees/mobile-first-ui/`.
- Go code: every function takes `ctx context.Context` first where applicable and passes it through; check every returned error; `slog` for logging. (The template/handler edits here mostly add struct fields and string literals — no new error paths — but honor these if you add any.)
- Run a single Go test: `just test -run TestName ./web/...`.
- Template defines are parsed together via `template.New("").Funcs(templateFuncs()).ParseFS(templateFS, "templates/*.html")` (`web/server.go:58`). **Any new `templates/*.html` file is auto-included** — no registration needed. The `dict` and `formatDate`/`formatDateTime` funcs already exist.
- `h.render(w, r, name, pageData{...})` auto-injects `CSRFToken`, `RunningTimers`, and timezone data, then executes the named define. Render tests call it directly.
- CSS-only tasks cannot be unit-tested. Their gate is: (a) existing render tests stay green (regression), (b) `just build` + `just test` pass, (c) an explicit manual viewport check via `just dev`. This is expected — do not invent meaningless assertions.

## File Structure

**Create:**
- `web/templates/bottomnav.html` — `bottomnav` define: the 4-tab bottom bar, active tab from `.ActiveNav`.
- `web/templates/account_menu.html` — `account_menu` define: the account `<dialog>` sheet (timezone form, Passkeys/Recovery links, Logout).
- `web/templates/fab.html` — `fab` define: floating action button, parametrized with `Href`/`Label`.
- `web/nav_render_internal_test.go` — render tests for bottom-nav active state and account-sheet CSRF/contents.

**Modify:**
- `web/handlers.go` — add `ActiveNav string` to `pageData` (line ~48); set it in each full-page handler.
- `web/templates/layout.html` — restructure `nav` (sticky header) and `footer` (bottom nav + account sheet) defines.
- `web/templates/ticket_list_page.html` — replace inline "New Ticket" button with `fab` include.
- `web/static/style.css` — full rewrite around the token system (the bulk of the work).

**Unchanged (verify only):** `login.html`, `activate*.html`, `recover.html`, `recovery_codes*.html` must NOT include the `nav`/`footer` defines (they are pre-auth / standalone). `ticket_list.html` drag handle markup stays as-is (CSS handles touch visibility).

---

## Task 1: Add `ActiveNav` field to pageData

**Files:**
- Modify: `web/handlers.go` (struct `pageData` ~line 48)

- [ ] **Step 1: Add the field**

In `web/handlers.go`, inside `type pageData struct { ... }`, add next to the other string fields (e.g., after `Title string` on line ~63):

```go
	ActiveNav         string // "tickets" | "reports" | "priorities" | "search"; empty = no tab highlighted
```

- [ ] **Step 2: Verify it compiles**

Run: `just test ./web/...`
Expected: PASS (no behavior change yet; existing tests unaffected).

- [ ] **Step 3: Commit**

```bash
git add web/handlers.go
git commit -m "feat(web): add ActiveNav field to pageData for bottom-nav highlighting"
```

---

## Task 2: Bottom-nav partial with active-tab highlighting (TDD)

**Files:**
- Create: `web/templates/bottomnav.html`
- Create: `web/nav_render_internal_test.go`

- [ ] **Step 1: Write the failing test**

Create `web/nav_render_internal_test.go`:

```go
package web

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// TestBottomNav_ActiveTab verifies the active section gets aria-current="page"
// and the others do not.
func TestBottomNav_ActiveTab(t *testing.T) {
	t.Parallel()

	h := newTestHandlers(t, time.Now)

	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", http.NoBody)
	w := httptest.NewRecorder()

	h.render(w, r, "bottomnav", pageData{ActiveNav: "reports"})
	body := w.Body.String()

	// The Reports tab is current.
	if !strings.Contains(body, `href="/reports" aria-current="page"`) {
		t.Fatalf("expected Reports tab to be aria-current; got %q", body)
	}
	// Exactly one tab is current.
	if got := strings.Count(body, `aria-current="page"`); got != 1 {
		t.Fatalf("expected exactly one current tab, got %d; body=%q", got, body)
	}
	// All four destinations are present.
	for _, href := range []string{`href="/"`, `href="/reports"`, `href="/priority"`, `href="/search"`} {
		if !strings.Contains(body, href) {
			t.Fatalf("expected nav to contain %s; got %q", href, body)
		}
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `just test -run TestBottomNav_ActiveTab ./web/...`
Expected: FAIL — `html/template: "bottomnav" is undefined` (the define does not exist yet).

- [ ] **Step 3: Create the bottomnav define**

Create `web/templates/bottomnav.html`. The active check compares `.ActiveNav` to each section key; the `tickets` tab links to `/` (the ticket index).

```html
{{define "bottomnav"}}
<nav class="bottom-nav" aria-label="Primary">
  <a href="/"{{if eq .ActiveNav "tickets"}} aria-current="page"{{end}} class="bottom-nav-item">
    <span class="bottom-nav-icon" aria-hidden="true">▤</span><span class="bottom-nav-label">Tickets</span>
  </a>
  <a href="/reports"{{if eq .ActiveNav "reports"}} aria-current="page"{{end}} class="bottom-nav-item">
    <span class="bottom-nav-icon" aria-hidden="true">▦</span><span class="bottom-nav-label">Reports</span>
  </a>
  <a href="/priority"{{if eq .ActiveNav "priorities"}} aria-current="page"{{end}} class="bottom-nav-item">
    <span class="bottom-nav-icon" aria-hidden="true">◆</span><span class="bottom-nav-label">Priorities</span>
  </a>
  <a href="/search"{{if eq .ActiveNav "search"}} aria-current="page"{{end}} class="bottom-nav-item">
    <span class="bottom-nav-icon" aria-hidden="true">⌕</span><span class="bottom-nav-label">Search</span>
  </a>
</nav>
{{end}}
```

> Note: in the test, `aria-current="page"` must immediately follow `href="/reports"` with a single space. The template above produces exactly `href="/reports" aria-current="page"` because the `{{if}}` opens with a leading space and no newline. Keep that spacing.

- [ ] **Step 4: Run test to verify it passes**

Run: `just test -run TestBottomNav_ActiveTab ./web/...`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add web/templates/bottomnav.html web/nav_render_internal_test.go
git commit -m "feat(web): add bottom-nav partial with active-tab highlighting"
```

---

## Task 3: Account-menu sheet partial (TDD)

The timezone control + Logout currently live in the `footer` define (`layout.html`). They move into an account `<dialog>` sheet. This task creates the `account_menu` define and tests it preserves the CSRF token and logout/timezone forms. (Wiring it into `footer` happens in Task 4.)

**Files:**
- Create: `web/templates/account_menu.html`
- Modify: `web/nav_render_internal_test.go`

- [ ] **Step 1: Write the failing test**

Append to `web/nav_render_internal_test.go`:

```go
// TestAccountMenu_HasCSRFAndActions verifies the account sheet keeps the CSRF
// token and exposes Logout, the timezone form, and the account links.
func TestAccountMenu_HasCSRFAndActions(t *testing.T) {
	t.Parallel()

	h := newTestHandlers(t, time.Now)

	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", http.NoBody)
	w := httptest.NewRecorder()

	h.render(w, r, "account_menu", pageData{})
	body := w.Body.String()

	for _, want := range []string{
		`name="_csrf"`,                 // CSRF preserved
		`action="/logout"`,             // Logout form
		`action="/settings/timezone"`,  // Timezone form
		`href="/passkeys"`,             // Passkeys link
		`href="/recovery-codes"`,       // Recovery codes link
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected account menu to contain %q; got %q", want, body)
		}
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `just test -run TestAccountMenu_HasCSRFAndActions ./web/...`
Expected: FAIL — `"account_menu" is undefined`.

- [ ] **Step 3: Confirm the real account route paths**

Run: `grep -nE '"(GET|POST) /(passkeys|recovery-codes|recovery_codes|settings/timezone|logout)' web/server.go`
Expected: prints the registered routes. **If the passkeys/recovery paths differ from `/passkeys` and `/recovery-codes`, use the real ones** in both the template (Step 4) and the test (Step 1).

- [ ] **Step 4: Create the account_menu define**

Create `web/templates/account_menu.html`. This reuses the existing timezone `<select>`/auto-detect pattern from the old `footer` and adds the account links + logout. (`.IANAZones` and `.TimezoneName` are injected by `render`.)

```html
{{define "account_menu"}}
<dialog id="account-dialog" class="sheet">
  <div class="sheet-body">
    <h2 class="sheet-title">Account</h2>

    <nav class="sheet-links">
      <a href="/passkeys">Passkeys</a>
      <a href="/recovery-codes">Recovery codes</a>
    </nav>

    <form method="POST" action="/settings/timezone"
          hx-post="/settings/timezone" hx-target="#footer" hx-swap="outerHTML"
          hx-on::after-request="document.getElementById('account-dialog').close()"
          class="sheet-form">
      <input type="hidden" name="_csrf" value="{{.CSRFToken}}">
      <label>Timezone
        <select name="timezone" required>
          {{range $z := .IANAZones}}
          <option value="{{$z}}"{{if eq $z $.TimezoneName}} selected{{end}}>{{$z}}</option>
          {{end}}
        </select>
      </label>
      <button type="submit" class="button">Save timezone</button>
    </form>

    <form method="POST" action="/logout" class="sheet-form">
      <input type="hidden" name="_csrf" value="{{.CSRFToken}}">
      <button type="submit" class="button danger">Log out</button>
    </form>

    <button type="button" class="button secondary"
            onclick="document.getElementById('account-dialog').close()">Close</button>
  </div>
</dialog>
{{end}}
```

- [ ] **Step 5: Run test to verify it passes**

Run: `just test -run TestAccountMenu_HasCSRFAndActions ./web/...`
Expected: PASS. (If it fails on a link path, fix per Step 3.)

- [ ] **Step 6: Commit**

```bash
git add web/templates/account_menu.html web/nav_render_internal_test.go
git commit -m "feat(web): add account-menu sheet partial (timezone, links, logout)"
```

---

## Task 4: Restructure layout.html chrome (sticky header + bottom nav + sheet)

Rewire the shared `nav` and `footer` defines. `nav` becomes the sticky header (logo + title + desktop links + account-menu button). `footer` becomes the bottom-nav + account sheet container, keeping the `#footer` id and the auto-timezone-detect script that other code targets.

**Files:**
- Modify: `web/templates/layout.html`

- [ ] **Step 1: Replace the `nav` define**

In `web/templates/layout.html`, replace the entire `{{define "nav"}}...{{end}}` block with:

```html
{{define "nav"}}
<header class="app-header">
  <a href="/" class="logo">slowmonster</a>
  <h1 class="app-title">{{if .Title}}{{.Title}}{{else}}slowmonster{{end}}</h1>
  <nav class="nav-links" aria-label="Sections">
    <a href="/">Tickets</a>
    <a href="/reports">Reports</a>
    <a href="/priority">Priorities</a>
    <a href="/search">Search</a>
  </nav>
  <button type="button" class="header-menu-button" aria-label="Account menu"
          onclick="document.getElementById('account-dialog').showModal()">☰</button>
</header>
{{end}}
```

- [ ] **Step 2: Replace the `footer` define**

Replace the entire `{{define "footer"}}...{{end}}` block with the version below. It keeps `id="footer"` (the timezone `hx-target`) and the auto-detect script, swaps the visible footer for the bottom nav, and includes the account sheet.

```html
{{define "footer"}}
<div id="footer">
  {{template "bottomnav" .}}
  {{template "account_menu" .}}

  {{if not .TimezoneIsSet}}
  <script>
    (function () {
      var tz = Intl.DateTimeFormat().resolvedOptions().timeZone;
      if (!tz) return;
      var fd = new FormData();
      fd.append('timezone', tz);
      fd.append('auto', '1');
      fd.append('_csrf', '{{.CSRFToken}}');
      fetch('/settings/timezone', {method: 'POST', body: fd, credentials: 'same-origin'})
        .then(function (r) { if (r.ok) location.reload(); });
    })();
  </script>
  {{end}}
</div>
{{end}}
```

> The `head` define (viewport meta, stylesheet link, htmx, sortable, csrf script) is unchanged — leave it exactly as-is.

- [ ] **Step 3: Verify the timezone-save path still renders**

The `setTimezone` handler renders the `footer` define (`handlers.go:1133` calls `renderWithLoc(w, "footer", ...)`). Confirm it still executes with the new `footer` (which now references `bottomnav` + `account_menu`).

Run: `just test ./web/...`
Expected: PASS — all existing render tests (including `csrf_render_internal_test.go` and the timezone tests) stay green, because `footer` still embeds `{{.CSRFToken}}` via `account_menu`.

- [ ] **Step 4: Verify full-page templates still execute end-to-end**

Run: `just test -run 'Render|CSRF|Timezone' ./web/...`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add web/templates/layout.html
git commit -m "feat(web): restructure header/footer into sticky header + bottom nav + account sheet"
```

---

## Task 5: Set `ActiveNav` in full-page handlers

Each full-page handler that renders authenticated chrome sets `ActiveNav` so the correct tab highlights. Pre-auth pages (login/activate/recover) render no nav and need nothing.

**Files:**
- Modify: `web/handlers.go`

- [ ] **Step 1: Find every full-page render call**

Run: `grep -nE 'h\.render\(w, r, "(ticket_list_page|ticket_detail_page|ticket_form|reports_list_page|report_detail_page|priorities_list_page|priority_page|search_page)\.html"' web/handlers.go web/handlers_*.go`
Expected: a list of call sites (and their surrounding `pageData{...}` literals).

- [ ] **Step 2: Add `ActiveNav` to each page-data literal**

For each call site found, set the matching value in the `pageData{...}` literal:

| Template | `ActiveNav` value |
| --- | --- |
| `ticket_list_page.html` | `"tickets"` |
| `ticket_detail_page.html` | `"tickets"` |
| `ticket_form.html` | `"tickets"` |
| `reports_list_page.html` | `"reports"` |
| `report_detail_page.html` | `"reports"` |
| `priorities_list_page.html` | `"priorities"` |
| `priority_page.html` | `"priorities"` |
| `search_page.html` | `"search"` |

Example — the ticket list handler (`handlers.go:213`):

```go
	h.render(w, r, "ticket_list_page.html", pageData{
		Title:     "Tickets",
		ActiveNav: "tickets",
		Tickets:   ticketsList,
		// ...existing fields unchanged...
	})
```

Example — the search handler (`handlers.go:1152`):

```go
	data := pageData{Title: "Search", ActiveNav: "search", Query: query}
```

Apply the analogous one-line addition at each site. Do not change any other field.

- [ ] **Step 3: Add a render test for one wired page**

Append to `web/nav_render_internal_test.go`:

```go
// TestTicketListPage_HighlightsTicketsTab is a thin end-to-end check that a
// full page passes ActiveNav through to the bottom nav.
func TestTicketListPage_HighlightsTicketsTab(t *testing.T) {
	t.Parallel()

	h := newTestHandlers(t, time.Now)

	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", http.NoBody)
	w := httptest.NewRecorder()

	h.render(w, r, "ticket_list_page.html", pageData{Title: "Tickets", ActiveNav: "tickets"})
	body := w.Body.String()

	if !strings.Contains(body, `href="/" aria-current="page"`) {
		t.Fatalf("expected Tickets tab current on ticket list page; got %q", body)
	}
}
```

- [ ] **Step 4: Run tests**

Run: `just test ./web/...`
Expected: PASS (new test + all existing).

- [ ] **Step 5: Commit**

```bash
git add web/handlers.go web/handlers_*.go web/nav_render_internal_test.go
git commit -m "feat(web): set ActiveNav per page so the bottom nav highlights the current section"
```

---

## Task 6: FAB on the ticket list (replace inline New button)

**Files:**
- Create: `web/templates/fab.html`
- Modify: `web/templates/ticket_list_page.html`

- [ ] **Step 1: Create the fab define**

Create `web/templates/fab.html`:

```html
{{define "fab"}}
<a href="{{.Href}}" class="fab" aria-label="{{.Label}}">
  <span aria-hidden="true">+</span>
</a>
{{end}}
```

- [ ] **Step 2: Use it in the ticket list page**

In `web/templates/ticket_list_page.html`, replace the `.page-header` block:

```html
    <div class="page-header">
      <h1>Tickets</h1>
      <a href="/tickets/new" class="button">New Ticket</a>
    </div>
```

with a heading that is hidden on mobile (the sticky header already shows the title) plus the FAB and an inline desktop button:

```html
    <div class="page-header">
      <h1 class="page-title-desktop">Tickets</h1>
      <a href="/tickets/new" class="button new-inline">New Ticket</a>
    </div>
    {{template "fab" (dict "Href" "/tickets/new" "Label" "New ticket")}}
```

(CSS in Task 11 shows `.new-inline` only at the desktop breakpoint and `.fab` only on mobile.)

- [ ] **Step 3: Verify it renders**

Run: `just test ./web/...`
Expected: PASS (templates still execute; no assertions changed).

- [ ] **Step 4: Commit**

```bash
git add web/templates/fab.html web/templates/ticket_list_page.html
git commit -m "feat(web): add FAB to ticket list, keep inline New button for desktop"
```

---

## Task 7: Design tokens + base reset/typography in style.css

From here the work is CSS. Each task is a coherent slice: edit `web/static/style.css`, then gate with `just build` + `just test` (regression) and a manual viewport note. Commit per slice.

**Files:**
- Modify: `web/static/style.css`

- [ ] **Step 1: Replace the `:root` block and base styles**

Replace the existing `:root { ... }` (lines ~3-19) and the `body { ... }` block with the token system:

```css
/* slowmonster web — Deep Dark, mobile-first */

:root {
  /* palette */
  --color-bg: #0e0f11;
  --color-surface: #16181c;
  --color-surface-2: #1d2025;
  --color-text: #e9eaec;
  --color-muted: #8b9098;
  --color-border: #23262c;
  --color-primary: #3b82f6;
  --color-primary-hover: #2f6fe0;
  --color-danger: #f0564a;
  --color-danger-hover: #e0463b;
  --color-badge: #1d2025;
  --color-badge-due-bg: #3a2c00;
  --color-badge-due-tx: #f5c451;
  --color-badge-priority-bg: #16263f;
  --color-badge-priority-tx: #7fb0ff;
  --color-running-bg: #103024;
  --color-running-tx: #4ade80;
  --focus-ring: rgba(59, 130, 246, 0.5);

  /* spacing scale (4px base) */
  --s-1: 4px;  --s-2: 8px;  --s-3: 12px;
  --s-4: 16px; --s-5: 24px; --s-6: 32px;

  /* type scale */
  --fs-xs: 12px; --fs-sm: 14px; --fs-base: 16px;
  --fs-lg: 18px; --fs-xl: 22px; --fs-2xl: 28px;

  /* radii */
  --r-sm: 8px; --r-md: 12px; --r-lg: 16px; --r-pill: 999px;
  --radius: var(--r-sm); /* back-compat alias for existing rules */

  /* layout */
  --max-width: 720px;
  --header-h: 56px;
  --bottom-nav-h: 60px;

  /* elevation */
  --shadow-1: 0 1px 2px rgba(0,0,0,.3);
  --shadow-fab: 0 8px 20px rgba(59,130,246,.5);
}

*, *::before, *::after { box-sizing: border-box; }

body {
  font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, sans-serif;
  background: var(--color-bg);
  color: var(--color-text);
  margin: 0;
  font-size: var(--fs-base);
  line-height: 1.5;
  /* room for the fixed header + bottom nav on mobile */
  padding-top: var(--header-h);
  padding-bottom: calc(var(--bottom-nav-h) + env(safe-area-inset-bottom));
}

:focus-visible { outline: 2px solid var(--focus-ring); outline-offset: 2px; }

@media (prefers-reduced-motion: reduce) {
  * { transition: none !important; animation: none !important; }
}
```

- [ ] **Step 2: Sweep remaining hardcoded values to tokens**

Through the rest of `style.css`, replace literals with tokens as you touch each block in later tasks. Mapping reference:

| Literal | Token |
| --- | --- |
| `#121212` | `var(--color-bg)` |
| `#1e1e1e` | `var(--color-surface)` |
| `#333` | `var(--color-border)` |
| `#5b9bf5` / `#4a8ae6` | `var(--color-primary)` / `var(--color-primary-hover)` |
| `#9a9a9a` | `var(--color-muted)` |
| `0.5rem`/`0.75rem`/`1rem`/`1.5rem`/`2rem` | `var(--s-2)`/`var(--s-3)`/`var(--s-4)`/`var(--s-5)`/`var(--s-6)` |
| `6px` radius | `var(--r-sm)` |

- [ ] **Step 3: Gate**

Run: `just build && just test ./web/...`
Expected: build succeeds, tests PASS. (CSS is embedded via `embed.FS`, so a syntactically broken file still builds; the real check is visual in Task 12.)

- [ ] **Step 4: Commit**

```bash
git add web/static/style.css
git commit -m "feat(web): introduce Deep Dark design tokens, base reset and typography"
```

---

## Task 8: Sticky header + bottom nav + FAB styles

**Files:**
- Modify: `web/static/style.css`

- [ ] **Step 1: Replace the old nav styles**

Remove the old `header nav`, `.nav-links` desktop styles and add the mobile-first header + bottom nav + FAB. Append/replace this block:

```css
/* App header (sticky, mobile-first) */
.app-header {
  position: fixed; top: 0; left: 0; right: 0; height: var(--header-h);
  display: flex; align-items: center; gap: var(--s-3);
  padding: 0 var(--s-4);
  background: var(--color-surface);
  border-bottom: 1px solid var(--color-border);
  box-shadow: var(--shadow-1);
  z-index: 50;
}
.app-header .logo { display: none; font-weight: 700; color: var(--color-text); text-decoration: none; }
.app-title {
  flex: 1; margin: 0; font-size: var(--fs-lg); font-weight: 700;
  letter-spacing: -0.02em; white-space: nowrap; overflow: hidden; text-overflow: ellipsis;
}
.app-header .nav-links { display: none; }
.header-menu-button {
  background: none; border: none; color: var(--color-muted);
  font-size: var(--fs-xl); line-height: 1; cursor: pointer;
  min-width: 44px; min-height: 44px; display: flex; align-items: center; justify-content: center;
}

/* Bottom tab bar (mobile) */
.bottom-nav {
  position: fixed; left: 0; right: 0; bottom: 0; z-index: 50;
  display: flex;
  height: calc(var(--bottom-nav-h) + env(safe-area-inset-bottom));
  padding-bottom: env(safe-area-inset-bottom);
  background: var(--color-surface);
  border-top: 1px solid var(--color-border);
}
.bottom-nav-item {
  flex: 1; display: flex; flex-direction: column; align-items: center; justify-content: center;
  gap: 2px; text-decoration: none; color: var(--color-muted); font-size: var(--fs-xs);
}
.bottom-nav-item[aria-current="page"] { color: var(--color-primary); }
.bottom-nav-icon { font-size: var(--fs-lg); line-height: 1; }

/* Floating action button */
.fab {
  position: fixed; right: var(--s-4);
  bottom: calc(var(--bottom-nav-h) + env(safe-area-inset-bottom) + var(--s-3));
  width: 56px; height: 56px; border-radius: var(--r-lg);
  display: flex; align-items: center; justify-content: center;
  background: var(--color-primary); color: #fff; font-size: 28px; line-height: 1;
  text-decoration: none; box-shadow: var(--shadow-fab); z-index: 40;
}
.new-inline { display: none; } /* desktop-only inline New button */
.page-title-desktop { display: none; } /* sticky header shows the title on mobile */
```

- [ ] **Step 2: Gate + manual check**

Run: `just test ./web/...` → PASS.
Manual (after Task 12 brings up `just dev`): header fixed at top with title + ☰; bottom bar with 4 tabs, active tab blue; FAB above the bar.

- [ ] **Step 3: Commit**

```bash
git add web/static/style.css
git commit -m "feat(web): sticky header, bottom tab bar, and FAB styles"
```

---

## Task 9: Touch-friendly rows, drag grip, badges, main spacing

**Files:**
- Modify: `web/static/style.css`

- [ ] **Step 1: Update `main`, list rows, drag handle, badges**

Replace the `main`, `.ticket-list`/row, `.drag-handle`, checkbox, and `.badge` rules with token-based, touch-sized versions:

```css
main { max-width: var(--max-width); margin: 0 auto; padding: var(--s-4) var(--s-4) var(--s-6); }

.ticket-list, .priority-list, .priorities-list, .reports-list { list-style: none; padding: 0; margin: 0; }

.ticket-list li, .priorities-list li, .reports-list li,
.priority-list li {
  border-bottom: 1px solid var(--color-border);
}
.ticket-list li, .priorities-list li, .reports-list li {
  display: flex; align-items: center; gap: var(--s-3); min-height: 52px; padding: 0 var(--s-2);
}

/* drag grip: always visible on touch (no hover reveal) */
.drag-handle {
  cursor: grab; color: var(--color-muted); user-select: none; touch-action: none;
  font-size: var(--fs-lg); line-height: 1; flex-shrink: 0; opacity: 0.6;
  min-width: 44px; min-height: 44px; display: flex; align-items: center; justify-content: center;
}
.drag-handle:active { cursor: grabbing; }
.drag-ghost { opacity: 0.3; }

.ticket-list input[type="checkbox"] {
  flex-shrink: 0; width: 22px; height: 22px; cursor: pointer; accent-color: var(--color-primary);
}

.ticket-list a, .priority-list > li > a, .priorities-list a, .reports-list a {
  display: flex; align-items: center; gap: var(--s-2); padding: var(--s-3) 0;
  text-decoration: none; color: var(--color-text); flex: 1; min-width: 0; min-height: 44px;
}
.ticket-list a:active, .priorities-list a:active, .reports-list a:active { background: var(--color-surface-2); }

.badge {
  display: inline-block; padding: 3px var(--s-2); border-radius: var(--r-pill);
  font-size: var(--fs-xs); font-weight: 600; background: var(--color-badge); color: var(--color-muted); white-space: nowrap;
}
.badge.priority { background: var(--color-badge-priority-bg); color: var(--color-badge-priority-tx); }
.badge.due { background: var(--color-badge-due-bg); color: var(--color-badge-due-tx); }
```

> Delete the old `.ticket-list li:hover .drag-handle { opacity: 1 }` rule — the grip is now always visible.

- [ ] **Step 2: Gate**

Run: `just test ./web/...` → PASS.

- [ ] **Step 3: Commit**

```bash
git add web/static/style.css
git commit -m "feat(web): touch-sized rows, always-visible drag grip, pill badges"
```

---

## Task 10: Forms, buttons, running banner, cards, account sheet

**Files:**
- Modify: `web/static/style.css`

- [ ] **Step 1: Update buttons, forms, login, banner, and add sheet styles**

Update these rules to tokens and add the `.sheet` styles for the account dialog. Key requirements: inputs at `var(--fs-base)` (16px, no iOS zoom); login uses `100dvh`.

```css
.button {
  display: inline-flex; align-items: center; justify-content: center;
  min-height: 44px; padding: 0 var(--s-4);
  background: var(--color-primary); color: #fff; border: none; border-radius: var(--r-md);
  font: inherit; font-size: var(--fs-sm); font-weight: 600; cursor: pointer; text-decoration: none;
}
.button:hover { background: var(--color-primary-hover); }
.button.secondary { background: var(--color-surface-2); color: var(--color-text); }
.button.danger { background: var(--color-danger); }
.button.danger:hover { background: var(--color-danger-hover); }
.button.small { min-height: 36px; padding: 0 var(--s-3); font-size: var(--fs-xs); }

.ticket-form input[type="text"], .ticket-form input[type="number"], .ticket-form textarea,
.login-card input, .row input[type="datetime-local"], .row input[type="number"],
.sheet select {
  width: 100%; padding: var(--s-3); border: 1px solid var(--color-border);
  border-radius: var(--r-md); font: inherit; font-size: var(--fs-base);
  background: var(--color-surface-2); color: var(--color-text);
}

.login-page { display: flex; justify-content: center; align-items: center; min-height: 100dvh; }

.running-banner {
  margin: 0 0 var(--s-4); padding: var(--s-3); background: var(--color-running-bg);
  border: 1px solid var(--color-border); border-radius: var(--r-md);
  display: flex; flex-direction: column; gap: var(--s-2);
}
.timer-running, .running-banner-since { color: var(--color-running-tx); }

/* Account sheet (mobile: bottom sheet; desktop override in Task 11) */
.sheet { border: none; padding: 0; background: transparent; max-width: 100%; width: 100%; }
.sheet::backdrop { background: rgba(0,0,0,.6); }
.sheet[open] { position: fixed; inset: auto 0 0 0; margin: 0; }
.sheet-body {
  background: var(--color-surface); border-top: 1px solid var(--color-border);
  border-radius: var(--r-lg) var(--r-lg) 0 0; padding: var(--s-5) var(--s-4) calc(var(--s-5) + env(safe-area-inset-bottom));
  display: flex; flex-direction: column; gap: var(--s-4);
}
.sheet-title { margin: 0; font-size: var(--fs-lg); }
.sheet-links { display: flex; flex-direction: column; gap: var(--s-2); }
.sheet-links a { color: var(--color-primary); text-decoration: none; min-height: 44px; display: flex; align-items: center; }
.sheet-form { display: flex; flex-direction: column; gap: var(--s-2); }
```

> The old `footer`/`dialog`/`#tz-dialog` rules can be removed (the visible desktop footer and the standalone timezone dialog are gone). Keep any `.error`, `.empty`, `.breadcrumbs`, `.ticket-notes`, `.ancestor-path` rules — just retoken their literals.

- [ ] **Step 2: Gate**

Run: `just test ./web/...` → PASS (CSRF/timezone render tests included).

- [ ] **Step 3: Commit**

```bash
git add web/static/style.css
git commit -m "feat(web): tokenized buttons/forms, 16px inputs, dvh login, account sheet styles"
```

---

## Task 11: Report-table horizontal scroll

Wide report tables must scroll horizontally instead of breaking the phone width.

**Files:**
- Modify: `web/templates/report_detail_partial.html`
- Modify: `web/static/style.css`

- [ ] **Step 1: Wrap the table**

Run: `grep -n '<table' web/templates/report_detail_partial.html` to locate the report table. Wrap the `<table class="report-table">...</table>` in a scroll container:

```html
<div class="table-scroll">
  <table class="report-table">
    <!-- existing rows unchanged -->
  </table>
</div>
```

- [ ] **Step 2: Add the scroll style**

In `web/static/style.css`:

```css
.table-scroll { overflow-x: auto; -webkit-overflow-scrolling: touch; }
.report-table { width: 100%; border-collapse: collapse; }
```

- [ ] **Step 3: Gate**

Run: `just test ./web/...` → PASS.

- [ ] **Step 4: Commit**

```bash
git add web/templates/report_detail_partial.html web/static/style.css
git commit -m "feat(web): horizontal-scroll wrapper for wide report tables on mobile"
```

---

## Task 12: Desktop breakpoint (≥640px)

Restore the centered top-nav column for wide screens.

**Files:**
- Modify: `web/static/style.css`

- [ ] **Step 1: Add the breakpoint block at the end of style.css**

```css
@media (min-width: 640px) {
  body { padding-top: 0; padding-bottom: 0; }

  /* header becomes a centered top nav */
  .app-header {
    position: static; height: auto; max-width: var(--max-width);
    margin: 0 auto; padding: var(--s-4); box-shadow: none;
    background: var(--color-bg); gap: var(--s-5);
  }
  .app-header .logo { display: block; }
  .app-title { display: none; }                 /* page provides its own h1 */
  .app-header .nav-links { display: flex; gap: var(--s-4); align-items: center; }
  .app-header .nav-links a { color: var(--color-muted); text-decoration: none; }
  .app-header .nav-links a:hover { color: var(--color-text); }

  .bottom-nav, .fab { display: none; }           /* no mobile chrome on desktop */
  .new-inline { display: inline-flex; }          /* inline New button returns */
  .page-title-desktop { display: block; }

  /* account sheet becomes a centered modal */
  .sheet[open] { inset: 0; display: flex; align-items: center; justify-content: center; }
  .sheet-body { max-width: 420px; border-radius: var(--r-lg); border: 1px solid var(--color-border); }
}
```

- [ ] **Step 2: Gate**

Run: `just build && just test ./web/...` → build + tests PASS.

- [ ] **Step 3: Commit**

```bash
git add web/static/style.css
git commit -m "feat(web): desktop breakpoint restores centered top-nav column"
```

---

## Task 13: Full verification pass

**Files:** none (verification only)

- [ ] **Step 1: Run the full test suite**

Run: `just test`
Expected: PASS, no `web` regressions.

- [ ] **Step 2: Lint**

Run: `just lint`
Expected: golangci-lint + nilaway clean. Fix any issues (e.g., gofumpt formatting on `handlers.go`) and re-run.

- [ ] **Step 3: Manual viewport verification**

Run: `just dev`, then in a browser (mobile viewport / devtools device toolbar, ~390px wide) log in and check:
  - Sticky header shows the page title + ☰; tapping ☰ opens the account sheet (timezone, Passkeys, Recovery codes, Logout); Save and Logout work (CSRF intact).
  - Bottom bar: 4 tabs, the current section highlighted; navigation works.
  - Ticket list: 52px rows, always-visible drag grip, drag-to-reorder works **by touch** (devtools touch emulation), FAB opens new-ticket form.
  - Forms: tapping an input does NOT zoom (16px). Login fills the viewport with no address-bar gap.
  - Reports detail: wide table scrolls horizontally without breaking layout.
  - Resize to ≥640px: bottom bar/FAB disappear, top nav + centered column return, inline New button reappears, account sheet centers as a modal.

- [ ] **Step 4: Commit any verification fixes**

```bash
git add -A
git commit -m "fix(web): address issues found in mobile verification pass"
```

(Skip if nothing needed fixing.)

---

## Self-Review (completed by plan author)

**Spec coverage:**
- Tokens (palette/spacing/type/radii/touch/elevation/motion) → Task 7. ✓
- Sticky header + bottom nav (4 tabs) + ActiveNav → Tasks 1–5, 8. ✓
- Account sheet (timezone/passkeys/recovery/logout) with CSRF → Tasks 3–4, 10. ✓
- FAB replacing inline New, desktop button returns → Tasks 6, 8, 12. ✓
- Touch rows, always-visible grip, no hover-only → Task 9. ✓
- 16px inputs (no iOS zoom), `100dvh` login → Task 10. ✓
- Report-table horizontal scroll → Task 11. ✓
- Desktop ≥640px breakpoint → Task 12. ✓
- Dialog → bottom sheet (mobile) / modal (desktop) → Tasks 10, 12. ✓
- Tests stay green + lint + manual verification → Tasks 4, 13. ✓

**Placeholder scan:** No TBD/TODO; every code/template/CSS step shows real content. Account route paths flagged for confirmation against `server.go` (Task 3 Step 3) rather than assumed.

**Type consistency:** `ActiveNav` (string) defined Task 1, used in templates Tasks 2/4 and handlers Task 5 with the same four values. Template define names (`bottomnav`, `account_menu`, `fab`) consistent across create/use sites. `#footer` id and `/settings/timezone` target preserved so existing timezone tests hold.
