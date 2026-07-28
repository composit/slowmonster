# Collapsible Notes on Ticket Detail — Design

Date: 2026-07-28
Branch: `notes-collapse`

## Goal

On the ticket detail page, notes can be long and push the timer controls and
child-ticket list below the fold. Collapse the notes section to its first 5
lines by default, and let the user expand it to the full text with a click.

## Scope

Only the ticket detail page's notes block (`web/templates/ticket_detail_partial.html`,
the `.ticket-notes` element). The search page already renders trimmed snippets
and the edit form uses a textarea; both are unchanged.

## Behavior

- When notes exceed 5 rendered lines, the `<pre>` is clamped to 5 lines with a
  "Show more ▾" affordance below it, and the block gets a pointer cursor.
- Clicking anywhere in the notes block toggles between collapsed and expanded;
  the affordance flips to "Show less ▴" when expanded.
- When notes fit in 5 lines or fewer, no clamp, no affordance, no click
  behavior — the block looks exactly as it does today.
- Collapsed is the default state on every page load and after every htmx swap
  of the ticket detail; no persistence.

## Implementation

CSS line-clamp plus a small vanilla-JS toggle, matching the existing pattern of
tiny standalone scripts (`drag.js`).

- **`web/templates/ticket_detail_partial.html`** — the notes block becomes:

  ```html
  <div class="ticket-notes">
    <h2>Notes</h2>
    <pre>{{.Ticket.Notes}}</pre>
    <button type="button" class="notes-toggle" hidden>Show more ▾</button>
  </div>
  ```

- **`web/static/style.css`** — new rules:
  - `.ticket-notes pre.collapsed` — `display: -webkit-box; -webkit-box-orient: vertical; -webkit-line-clamp: 5; line-clamp: 5; overflow: hidden;` plus a
    fade-out on the last visible line (a positioned `::after` gradient overlay).
  - `.ticket-notes.expandable` — `cursor: pointer;`
  - `.notes-toggle` — link-styled, muted, no border/background.

- **`web/static/notes.js`** (new) —
  - `init()`: for each `.ticket-notes pre`, apply `collapsed`, then compare
    `scrollHeight` to `clientHeight`. If it overflows, mark the container
    `expandable` and unhide the toggle button; otherwise remove `collapsed`.
  - Runs on `DOMContentLoaded` and on `htmx:load` (fired for content newly
    added by htmx swaps, which is how the ticket detail partial re-renders).
  - One delegated `click` listener on `document`: a click inside an
    `.expandable` notes block toggles the `collapsed` class and flips the
    button label.

- **`web/templates/layout.html`** — add `<script src="/static/notes.js" defer></script>`.

## Error handling

No new failure modes: no server changes, no network calls. If JS fails to run,
`collapsed` is never applied and the full notes render as today (graceful
degradation).

## Testing

- Go render test in the `web` package (pattern:
  `child_count_render_internal_test.go`) asserting the ticket detail partial
  renders the `<pre>` and hidden `.notes-toggle` button when notes are present,
  and omits the block when notes are empty.
- The repo has no JS test infrastructure; clamp/toggle behavior is verified
  manually against `just dev` on tickets with short (≤5 lines) and long notes,
  including after an htmx swap.
