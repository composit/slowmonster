# Running Timers Banner — Design

## Overview

Every authenticated full-page in the web UI gains a small banner at the top
of `<main>` that lists the current user's running timers. Each row shows the
ticket description as a link to the ticket, a "since {start time}" timestamp
in the user's timezone, and an inline Stop button. When the user has no
running timers, no banner element renders at all.

## Motivation

Running timers are easy to forget. Today they only surface inside the
ticket-detail page for the specific ticket whose timer is running, plus a
stub `/current` route whose handler has a `// TODO: render current timers
template` and renders the literal string "No running timers." regardless of
state. There is no way to see, from any other page, that a timer is running,
and no way to stop it without first navigating to the ticket. A persistent
top-of-page banner makes running timers visible and stoppable from anywhere.

## Scope

In scope:

- A new `running_banner` template, included at the top of every
  authenticated full-page template.
- A query for the user's running timers, executed once per full-page render
  inside `handlers.render`, populating a new `pageData.RunningTimers` slice.
- An inline Stop button in each banner row that posts to the existing
  `POST /tickets/{id}/stop` endpoint and swaps the banner.
- Branching in the stop handler on the `HX-Target` header so the same
  endpoint can return either `timer_controls.html` (existing per-ticket
  caller) or `running_banner` (new banner caller).
- Removal of the placeholder `/current` route and `current_timers.html`
  template, which the banner replaces.

Out of scope:

- Real-time refresh of the banner from other pages. Starting or stopping a
  timer from the per-ticket controls does not update the banner via OOB
  swap; the banner refreshes on the next full page load. Documented and
  accepted.
- Polling or websockets.
- Showing elapsed duration as a live counter; we render only the start time
  ("since {start}").
- Surfacing running timers in any non-web client (CLI, gRPC API).
- A separate timer-id-driven endpoint such as `POST /timers/{id}/stop`.
- Changes to login or any pre-auth surface.

## Data flow

`pageData` gains one field:

```go
RunningTimers []tickets.Time
```

`tickets.Time` already carries the joined `Description` from the tickets
table, so the banner needs no additional query for ticket descriptions.

`handlers.render` populates `RunningTimers` on every authenticated call,
including partial responses (HTMX swaps for timer/time/amount rows etc.).
The cost is a single indexed query per render and is accepted as the
tradeoff for keeping population in one place rather than opting in per
call site. Partial templates that don't reference `RunningTimers` simply
discard the field. Implementation:

1. Read `userID` from request context using `userIDFromRequest`. Skip the
   query if context has no user ID (defensive — current routing means
   `render` is only called from authenticated handlers, but `render` should
   not panic if that ever changes).
2. Call `tickets.GetTimesByUserID(r.Context(), userID, &tickets.TimeQuery{
   UserID: userID, OmitEnded: true })` — same query the stub `/current`
   handler uses today.
3. Sort the result oldest-first by `started_at` (oldest timer at the top so
   the longest-running entry is most visible).
4. On query error, log and continue with `RunningTimers` left as nil.
   A banner that fails to render must not 500 the underlying page.
5. Assign the slice to `data.RunningTimers` before calling `renderWithLoc`.

`renderWithLoc` is unchanged structurally; the new field flows through it
into the template the same way `IANAZones` does.

## Templates

### New: `web/templates/running_banner.html`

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

The wrapping `{{if .RunningTimers}}` guarantees no element exists when
there are no running timers, so the absence-of-element test is meaningful.

### Modified full-page templates

Each of the following gains a `{{template "running_banner" .}}` line as the
first child of `<main>`:

- `web/templates/ticket_list_page.html`
- `web/templates/ticket_detail_page.html`
- `web/templates/ticket_form.html`

`web/templates/login.html` is not modified.

### Removed templates

- `web/templates/current_timers.html` — deleted. The banner subsumes it,
  and no nav link or hyperlink points at `/current` anywhere in the
  codebase.

## Routing changes

In `web/server.go`:

- `mux.Handle("GET /current", h.requireAuth(http.HandlerFunc(h.currentTimers)))`
  is removed.
- The `currentTimers` handler in `web/handlers.go` is removed.

## Stop handler branching

`handlers.stopTimer` and (for symmetry with how the codebase already shapes
these) `handlers.startTimer` currently render `timer_controls.html` on
HTMX requests. We extend `stopTimer` to branch:

```go
if isHTMX(r) {
    if r.Header.Get("HX-Target") == "running-banner" {
        // Re-fetch running timers for this user, render running_banner partial.
        return
    }
    // Existing path: render timer_controls.html for the ticket.
}
```

`startTimer` is not modified — Start does not appear in the banner.

The banner re-render uses the same query as `render`, so the partial
response and a subsequent full-page render produce consistent content.

## Styling

New CSS classes added to `web/static/style.css`, mirroring the existing
`.timer-running` / `--color-running` patterns:

- `.running-banner` — container, top margin, subtle border or background
  using `--color-running`.
- `.running-banner-row` — flex row, link grows, since-text dim
  (`--color-muted`), button on the right.
- `.running-banner-link`, `.running-banner-since` — typography only.

The Stop button reuses the existing `.button.danger.small` classes; no new
button styling.

## Testing

New tests in `web/handlers_test.go`, following existing patterns:

1. **Banner renders running timers.** Seed two running times (no
   `ended_at`) for a user with two distinct tickets. GET `/`. Assert the
   response body contains an `id="running-banner"` element and both ticket
   descriptions appear inside `<a href="/tickets/...">` anchors within
   that element.
2. **Banner is absent when no timers are running.** Seed a user with one
   ended time and one closed ticket. GET `/`. Assert the response body
   contains no `id="running-banner"` element.
3. **Stop from banner re-renders banner.** Seed a user with one running
   timer. POST `/tickets/{id}/stop` with `HX-Request: true` and
   `HX-Target: running-banner`. Assert the response is the
   `running_banner` partial (specifically: empty body, since the only
   running timer was just stopped — i.e. the response does not contain
   `id="running-banner"`, because the `{{if .RunningTimers}}` short-
   circuits) and does not contain the substring `timer-controls`.
4. **Existing stop behavior preserved.** Existing tests covering
   `POST /tickets/{id}/stop` with no `HX-Target` (or with the per-ticket
   target `#timer-controls`) continue to expect `timer_controls.html`
   output and continue to pass without modification.

## Failure modes

- **Database error during banner query in `render`.** Logged at warn,
  banner not rendered, page renders normally without the banner. The user
  loses banner visibility for one page load.
- **Database error during stop handler's banner re-fetch.** Falls through
  to a 500, same as any other server error in that handler today.
- **Race: timer ends between page render and Stop click.** Stop handler
  finds no running time for the ticket and falls through its existing
  no-running-time path; with `HX-Target: running-banner`, re-renders the
  banner reflecting current state.
