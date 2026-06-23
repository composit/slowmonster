# Mobile-First UI Redesign — Design Spec

**Date:** 2026-06-23
**Branch:** `mobile-first-ui`
**Scope:** The `web/` server-rendered HTML frontend only. No changes to `api/`, `slowmo/`, or `internal/` domain logic.

## Problem

The web UI is used mostly on mobile devices, but it was built desktop-first:

- `web/static/style.css` (592 lines) contains **no media queries** — the layout is a fixed `max-width: 720px` column with a horizontal top nav that crowds on a phone.
- Several affordances are **hover-only** and therefore invisible/unusable on touch — most importantly the drag-reorder handle (`.ticket-list li:hover .drag-handle { opacity: 1 }`).
- Form inputs are below 16px, triggering iOS zoom-on-focus. Tap targets are small. The login card uses `100vh` (mobile address-bar gap). Styling is ad-hoc (scattered `0.5rem`/`0.75rem`/`0.875rem`/`0.95rem` values, flat 6px radius) rather than a coherent system.

## Goals

1. A **mobile-first**, native-app-feeling layout (bottom tab bar, sticky header, touch-sized controls).
2. A **fuller visual refresh** that evolves — not replaces — the existing dark identity ("Deep Dark"), with a focus on **simplicity**.
3. **Consistency**: a single design-token system used everywhere, replacing ad-hoc values.
4. **No new dependencies / no build step** — stay in the grain of the no-build, single-stylesheet, server-rendered app.

## Non-Goals

- No light or system-adaptive theme (dark-only, matching today). Can revisit later.
- No CSS framework, utility library, or build pipeline.
- No changes to routing, data access, auth, or the gRPC/CLI surfaces.
- No new product features — this is presentation only. (One small page-data field is added for nav state.)

## Decisions (from brainstorming)

| Decision | Choice |
| --- | --- |
| Redesign depth | Mobile-first rethink (native-app feel), not a responsive patch |
| Desktop behavior | Adapt at a breakpoint: bottom tab bar on phones; centered top-nav 720px column on desktop |
| Visual style | Fuller refresh, "Deep Dark" — refined evolution of current dark theme; simplicity-first |
| Color scheme | Dark-only |
| Bottom nav | 4 tabs: Tickets, Reports, Priorities, Search |
| Account actions | Logout, Timezone, Passkeys, Recovery codes live behind a header menu (account bottom-sheet) |
| Implementation | Approach A — hand-written design-token CSS, no new dependencies |

## Design System (tokens)

Defined once in `:root` in `style.css`, referenced everywhere.

**Palette (Deep Dark, refined):**

| Token | Value | Use |
| --- | --- | --- |
| `--bg` | `#0e0f11` | App background |
| `--surface` | `#16181c` | Cards, header, tab bar |
| `--surface-2` | `#1d2025` | Inputs, pressed states |
| `--text` | `#e9eaec` | Primary text |
| `--muted` | `#8b9098` | Secondary text |
| `--border` | `#23262c` | Hairline dividers/borders |
| `--primary` | `#3b82f6` | Action blue |
| `--primary-hover` | `#2f6fe0` | Action hover/pressed |
| `--badge-priority-bg` / `-tx` | `#16263f` / `#7fb0ff` | Priority badge |
| `--badge-due-bg` / `-tx` | `#3a2c00` / `#f5c451` | Due badge |
| `--running-bg` / `-tx` | `#103024` / `#4ade80` | Running-timer accents |
| `--danger` / `--danger-hover` | `#f0564a` / `#e0463b` | Destructive actions |
| `--focus-ring` | `rgba(59,130,246,.5)` | Focus outline |

**Scales:**

- **Spacing** (4px base): `--s-1: 4px`, `--s-2: 8px`, `--s-3: 12px`, `--s-4: 16px`, `--s-5: 24px`, `--s-6: 32px`.
- **Type:** `--fs-xs: 12px`, `--fs-sm: 14px`, `--fs-base: 16px`, `--fs-lg: 18px`, `--fs-xl: 22px`, `--fs-2xl: 28px`. Body line-height 1.5; headings ~1.2. Weights 400/600/700. **Inputs must be ≥16px** to prevent iOS zoom-on-focus.
- **Radii:** `--r-sm: 8px`, `--r-md: 12px`, `--r-lg: 16px`, `--r-pill: 999px`.
- **Touch:** controls (rows, tabs, buttons, FAB, menu items) ≥44px tap height; checkboxes 22px.
- **Elevation:** hairline border + faint shadow on header & tab bar; real shadow on FAB.
- **Motion:** 120–160ms ease transitions; wrap non-essential motion in `@media (prefers-reduced-motion: reduce)`.

## Layout & Navigation

**Mobile (default, `< 640px`):**

- **Sticky top header:** screen title (left) + `☰` account-menu button (right). Background `--bg`, hairline bottom border.
- **Running-timers banner** rendered directly under the header (existing `running_banner` partial, restyled).
- **Scrolling content** region.
- **Fixed bottom tab bar:** 4 tabs (icon + label) — Tickets, Reports, Priorities, Search. Active tab driven by a new `ActiveNav` page-data field. Bottom padding via `env(safe-area-inset-bottom)` for notched phones.
- **FAB** (`+`) bottom-right above the tab bar on list screens; it replaces the inline `.page-header` "New" button on mobile. New-ticket flow keeps the existing server-rendered `ticket_form` page (no modal).

**Desktop (`>= 640px` breakpoint):**

- Bottom tab bar is hidden.
- Header becomes the centered top nav (logo + section links + account menu) over the existing 720px max-width column — today's layout, refined with the new tokens.
- The inline "New"/primary action button returns in `.page-header`; FAB hidden.

**Account menu (bottom-sheet):** opened by the header `☰`. Contains Timezone setting, Passkeys, Recovery codes, and Logout. Implemented by restyling the existing `<dialog>` pattern as a slide-up full-width sheet on mobile / centered modal on desktop. **Must preserve the CSRF token** in the timezone and logout forms (guarded by existing render tests).

## Page-by-Page Application

- **`layout.html` (keystone):** restructure the `nav` define into the sticky header; add new `bottomnav` and `account_menu` partials; move the `footer` timezone control + Logout into the account sheet.
- **List pages** (`ticket_list`, `priorities_list_page`, `reports_list_page`): token-based ~52px touch rows; **always-visible drag grip** replacing the hover-reveal; FAB include for the add action.
- **Ticket detail** (`ticket_detail_page` / `ticket_detail_partial`): card-based notes, token timer controls (`timer_controls`), tappable sub-ticket rows, restyled breadcrumbs.
- **Reports detail** (`report_detail_page` / `report_detail_partial`): wrap wide tables in a horizontal-scroll container so they don't break phone width.
- **Forms** (`ticket_form`, `login`, `recover`, `activate*`, `recovery_codes*`, `oauth_consent`): 16px full-width inputs, larger tap targets, consistent token styling. Login/activate cards switch `100vh` → `100dvh`.
- **Edit rows** (`time_row`, `amount_row`): touch-sized `datetime-local`/number inputs that wrap cleanly.
- **`<dialog>` elements:** bottom-sheet on mobile, centered modal on desktop.

## Touch Interactions

- Minimum 44px tap targets across rows, tabs, buttons, FAB, and menu items; 22px checkboxes.
- Drag-reorder keeps **SortableJS** (already touch-capable; `touch-action: none` already set) but with the persistent grip instead of hover-reveal.
- No hover-only affordances: add `:active` pressed states; keep `:hover` for desktop pointers only.
- 16px input baseline (no iOS zoom); `prefers-reduced-motion` honored.

## Files Touched

**CSS**
- `web/static/style.css` — full rewrite around the token system (the bulk of the work).

**Templates**
- `web/templates/layout.html` — restructure `head`/`nav`/`footer`.
- New partials: `web/templates/bottomnav.html`, `web/templates/account_menu.html`, `web/templates/fab.html`.
- ~11 page templates — swap `.page-header` usage for the header/FAB pattern; wrap report tables; apply tokens.

**Go**
- `web/handlers.go` — add an `ActiveNav string` field to the shared page-data struct and set it per handler. Follow repo conventions: every function takes `ctx context.Context` first and passes it through; check every returned error.

## Testing & Verification

- Existing render tests must stay green — especially `csrf_render_internal_test.go` and the other `*_render_internal_test.go` guards (the account sheet must keep CSRF tokens in the logout/timezone forms; new partials must not break template embedding).
- Run `just test` (`go test -race ./...`) and `just lint` (golangci-lint + nilaway).
- Manual visual verification at a phone-width viewport via `just dev`, checking: bottom-nav active states, FAB, drag-reorder on touch, account sheet, no iOS zoom on inputs, safe-area padding, and the ≥640px breakpoint swap.

## Risks / Watch-outs

- **CSRF preservation** when relocating the timezone/logout forms into the account sheet — covered by existing render tests.
- **`ActiveNav` plumbing** must be set on every full-page handler or tabs won't highlight correctly; default empty is acceptable (no tab active).
- **Drag-reorder** behavior must be re-checked on a real touch device after the grip change.
- Keep the diff confined to `web/` — no scope creep into domain/API layers.

## Out of Scope (explicitly deferred)

- Light/system-adaptive theming.
- Swipe gestures (swipe-to-complete/delete).
- Bottom-sheet add flow (we keep the existing form page).
