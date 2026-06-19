# Child Ticket Counts Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Show a badge on each listed ticket displaying the number of its direct, non-closed children, on both the root tickets page and the detail page's "Child Tickets" section.

**Architecture:** A single grouped SQL query (`internal/tickets`) computes child counts for all displayed tickets at once (no N+1). The counts ride on `pageData` (`web/handlers.go`); the shared `ticket_list_item` template (`web/templates/ticket_list.html`) renders a badge when the count is positive. The item template stays valid in both render contexts — a `dict` (list path) and a `pageData` (single-fragment toggle path) — because it reads a `ChildCount` key/field present in both.

**Tech Stack:** Go 1.26, pgx/v5 (`pgx.NamedArgs`), `html/template`, htmx, PostgreSQL. Build/test via `just`.

**Working directory:** This worktree, `trees/child-ticket-counts` (branch `child-ticket-counts`). All paths below are relative to the worktree root.

**Spec:** `docs/superpowers/specs/2026-06-19-child-ticket-counts-design.md`

---

## File Structure

- `internal/tickets/ticket.go` — **Modify.** Add `CountOpenChildren`.
- `internal/tickets/count_children_integration_test.go` — **Create.** Integration test for `CountOpenChildren` (build-tagged).
- `web/handlers.go` — **Modify.** Add `ChildCounts` + `ChildCount` fields to `pageData`; add a `ticketIDs` helper; wire counts in `rootTickets`, `ticketDetail`, and `toggleComplete`.
- `web/templates/ticket_list.html` — **Modify.** Pass the count into each item; render the badge.
- `web/child_count_render_internal_test.go` — **Create.** No-DB unit tests for badge rendering in both render contexts.

---

## Task 1: Data layer — `CountOpenChildren`

**Files:**
- Modify: `internal/tickets/ticket.go` (add function after `GetTicketsByParent`, ~line 111)
- Test: `internal/tickets/count_children_integration_test.go` (create)

**Note on "open":** Mirror `web/handlers.go`'s `filterOpen`, which excludes only **closed** tickets (`closed_at IS NULL`) — completed-but-not-closed children still count. This keeps the badge consistent with what the list shows when drilled into.

**Note on TDD here:** This function talks to Postgres, so its test is build-tagged `integrationTest` and needs the dev DB up (`just dev`). Run the red/green steps with `just test-integration`, not plain `just test`.

**Environment note:** The current execution environment has Go + `just` but **no Postgres/podman**. The integration test is written to `t.Skip` gracefully when no DB is reachable. So in this environment: the "red" step is a *compile failure* (undefined function), and after implementation the test *compiles and SKIPs* rather than passing with real assertions. The real assertion-level PASS happens in Task 5 where `just dev` is available. Verifying compilation under the build tag (`go test -tags integrationTest`) is the bar for this task here.

- [ ] **Step 1: Write the failing integration test**

Create `internal/tickets/count_children_integration_test.go`:

```go
//go:build integrationTest

package tickets_test

import (
	"context"
	"os"
	"strconv"
	"testing"

	"github.com/google/uuid"

	"git.sr.ht/~mr_mattr/slowmonster/internal/database"
	"git.sr.ht/~mr_mattr/slowmonster/internal/tickets"
)

// connectTestPool wires database.Pool to the local dev Postgres using the same
// SLOWMOSRV_DB_* env vars the server reads (see dev/docker-compose.yml).
// Defaults match the dev compose stack. Skips the test if no host is reachable.
func connectTestPool(ctx context.Context, t *testing.T) {
	t.Helper()

	getenv := func(key, def string) string {
		if v := os.Getenv(key); v != "" {
			return v
		}
		return def
	}

	port, err := strconv.Atoi(getenv("SLOWMOSRV_DB_PORT", "5432"))
	if err != nil {
		t.Fatalf("bad SLOWMOSRV_DB_PORT: %v", err)
	}

	cfg := &database.Config{
		User:     getenv("SLOWMOSRV_DB_USER", "slowmonster"),
		Password: getenv("SLOWMOSRV_DB_PASSWORD", "slowmonster"),
		DBName:   getenv("SLOWMOSRV_DB_DBNAME", "slowmonster"),
		Host:     getenv("SLOWMOSRV_DB_HOST", "localhost"),
		Port:     port,
		SSLMode:  getenv("SLOWMOSRV_DB_SSLMODE", "disable"),
	}

	if errPool := database.SetPool(ctx, cfg); errPool != nil {
		t.Skipf("no dev database reachable (run `just dev`): %v", errPool)
	}
}

// devUserID returns the seeded "dev" user's UUID (see dev/seed.sql).
func devUserID(ctx context.Context, t *testing.T) uuid.UUID {
	t.Helper()

	var id uuid.UUID
	err := database.Pool.QueryRow(ctx, `SELECT id FROM users WHERE username = 'dev'`).Scan(&id)
	if err != nil {
		t.Skipf("dev user missing (run `just seed`): %v", err)
	}
	return id
}

func TestCountOpenChildren(t *testing.T) {
	ctx := context.Background()
	connectTestPool(ctx, t)
	userID := devUserID(ctx, t)

	// Parent A: 2 open children + 1 closed child. Parent B: 0 children.
	parentA, err := tickets.CreateTicket(ctx, userID, &tickets.Ticket{Description: "parent A"})
	if err != nil {
		t.Fatalf("create parent A: %v", err)
	}
	parentB, err := tickets.CreateTicket(ctx, userID, &tickets.Ticket{Description: "parent B"})
	if err != nil {
		t.Fatalf("create parent B: %v", err)
	}

	created := []uuid.UUID{parentA.ID, parentB.ID}
	t.Cleanup(func() {
		_, _ = database.Pool.Exec(ctx, `DELETE FROM tickets WHERE id = ANY($1)`, created)
	})

	for i := 0; i < 2; i++ {
		child, errChild := tickets.CreateTicket(ctx, userID, &tickets.Ticket{
			Description: "open child",
			ParentID:    &parentA.ID,
		})
		if errChild != nil {
			t.Fatalf("create open child: %v", errChild)
		}
		created = append(created, child.ID)
	}

	closedChild, err := tickets.CreateTicket(ctx, userID, &tickets.Ticket{
		Description: "closed child",
		ParentID:    &parentA.ID,
	})
	if err != nil {
		t.Fatalf("create closed child: %v", err)
	}
	created = append(created, closedChild.ID)
	if _, err = database.Pool.Exec(ctx,
		`UPDATE tickets SET closed_at = now() WHERE id = $1`, closedChild.ID); err != nil {
		t.Fatalf("close child: %v", err)
	}

	counts, err := tickets.CountOpenChildren(ctx, userID, []uuid.UUID{parentA.ID, parentB.ID})
	if err != nil {
		t.Fatalf("CountOpenChildren: %v", err)
	}

	if got := counts[parentA.ID]; got != 2 {
		t.Errorf("parent A count = %d, want 2 (closed child must not count)", got)
	}
	if _, ok := counts[parentB.ID]; ok {
		t.Errorf("parent B should be absent from map (0 children), got %d", counts[parentB.ID])
	}
}

func TestCountOpenChildren_EmptyInput(t *testing.T) {
	ctx := context.Background()
	connectTestPool(ctx, t)

	counts, err := tickets.CountOpenChildren(ctx, uuid.New(), nil)
	if err != nil {
		t.Fatalf("CountOpenChildren(nil): %v", err)
	}
	if len(counts) != 0 {
		t.Errorf("empty input should yield empty map, got %d entries", len(counts))
	}
}
```

- [ ] **Step 2: Run the test to verify it fails**

Run (dev stack must be up — `just dev` first):
```
just test-integration -run TestCountOpenChildren ./internal/tickets/...
```
Expected: compile failure — `undefined: tickets.CountOpenChildren`.

- [ ] **Step 3: Implement `CountOpenChildren`**

In `internal/tickets/ticket.go`, add immediately after `GetTicketsByParent` (after ~line 111):

```go
// CountOpenChildren returns, for each parent ID, the number of direct children
// that are not closed (closed_at IS NULL), scoped to userID. This mirrors the
// web frontend's filterOpen rule so the count matches what the ticket list
// displays. Parents with zero open children are absent from the returned map.
// An empty parentIDs slice returns an empty map without querying.
func CountOpenChildren(ctx context.Context, userID uuid.UUID, parentIDs []uuid.UUID) (map[uuid.UUID]int, error) {
	counts := make(map[uuid.UUID]int, len(parentIDs))
	if len(parentIDs) == 0 {
		return counts, nil
	}

	rows, err := database.Pool.Query(ctx,
		`SELECT parent_id, COUNT(*) AS n
		FROM tickets
		WHERE user_id = @user_id
			AND parent_id = ANY(@parent_ids)
			AND closed_at IS NULL
		GROUP BY parent_id`,
		pgx.NamedArgs{"user_id": userID, "parent_ids": parentIDs})
	if err != nil {
		return nil, fmt.Errorf("error counting open children: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var parentID uuid.UUID
		var n int
		if errScan := rows.Scan(&parentID, &n); errScan != nil {
			return nil, fmt.Errorf("error scanning child count row: %w", errScan)
		}
		counts[parentID] = n
	}

	if errRows := rows.Err(); errRows != nil {
		return nil, fmt.Errorf("error iterating child count rows: %w", errRows)
	}

	return counts, nil
}
```

- [ ] **Step 4: Run the test to verify it passes**

Run:
```
just test-integration -run TestCountOpenChildren ./internal/tickets/...
```
Expected, **with a live DB** (`just dev`): PASS (both `TestCountOpenChildren` and `TestCountOpenChildren_EmptyInput`). Expected **without a DB** (current env): the package compiles under the `integrationTest` tag and the tests report SKIP (no `FAIL`). Either outcome — PASS or SKIP, but never compile error or FAIL — satisfies this step here.

- [ ] **Step 5: Lint**

Run:
```
just lint
```
Expected: no new findings.

- [ ] **Step 6: Commit**

```bash
git add internal/tickets/ticket.go internal/tickets/count_children_integration_test.go
git commit -m "feat(tickets): add CountOpenChildren for direct non-closed child counts"
```

---

## Task 2: Web layer — `pageData` fields + `ticketIDs` helper

**Files:**
- Modify: `web/handlers.go` (`pageData` struct ~lines 54-79; add helper near `filterOpen` ~line 802)

This task adds the plumbing the template and later wiring depend on. Verified by `go build`; behavior is exercised in Tasks 3-4.

- [ ] **Step 1: Add fields to `pageData`**

In `web/handlers.go`, inside the `pageData` struct, add these two fields (place them with the other reference-type fields, e.g. right after the `Breadcrumbs []tickets.Ticket` line):

```go
	ChildCounts       map[uuid.UUID]int
	ChildCount        int
```

- [ ] **Step 2: Add the `ticketIDs` helper**

In `web/handlers.go`, add next to `filterOpen` (~line 812):

```go
// ticketIDs returns the IDs of the given tickets, preserving order. Used to
// batch-fetch per-ticket child counts in one query.
func ticketIDs(tix []tickets.Ticket) []uuid.UUID {
	ids := make([]uuid.UUID, len(tix))
	for i := range tix {
		ids[i] = tix[i].ID
	}

	return ids
}
```

- [ ] **Step 3: Verify it compiles**

Run:
```
just test -run TestNothingMatchesThis ./web/...
```
Expected: build succeeds, `0 tests`. (No behavior to assert yet; `go vet`/build is the check.)

- [ ] **Step 4: Commit**

```bash
git add web/handlers.go
git commit -m "feat(web): add child-count fields to pageData and ticketIDs helper"
```

---

## Task 3: Template — render the child-count badge (TDD, no DB)

**Files:**
- Create: `web/child_count_render_internal_test.go`
- Modify: `web/templates/ticket_list.html`

These tests render templates directly via `h.render` (no DB), following the pattern in `web/ticket_completed_internal_test.go`. They cover both render contexts: the list path (`ticket_list`, which builds a `dict`) and the single-fragment path (`ticket_list_item`, rendered with a `pageData`).

- [ ] **Step 1: Write the failing rendering tests**

Create `web/child_count_render_internal_test.go`:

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

// TestTicketList_ChildCountBadge verifies the list path: a ticket with a
// positive count in ChildCounts shows a badge with the number and tooltip; a
// ticket absent from the map shows no badge.
func TestTicketList_ChildCountBadge(t *testing.T) {
	t.Parallel()

	h := newTestHandlers(t, time.Now)

	withKids := uuid.New()
	noKids := uuid.New()

	data := pageData{
		Tickets: []tickets.Ticket{
			{ID: withKids, Description: "Has children"},
			{ID: noKids, Description: "Lonely"},
		},
		ChildCounts: map[uuid.UUID]int{withKids: 2},
	}

	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", http.NoBody)
	w := httptest.NewRecorder()

	h.render(w, r, "ticket_list", data)
	body := w.Body.String()

	if !strings.Contains(body, `title="2 open children"`) {
		t.Fatalf("expected child-count tooltip for ticket with 2 children; got %q", body)
	}
	if got := strings.Count(body, "open children"); got != 1 {
		t.Fatalf("expected exactly one child-count badge, got %d; body=%q", got, body)
	}
}

// TestTicketListItem_ChildCountFromPageData verifies the single-fragment path
// (used by toggleComplete): ChildCount comes from the pageData field, not a map.
func TestTicketListItem_ChildCountFromPageData(t *testing.T) {
	t.Parallel()

	h := newTestHandlers(t, time.Now)
	id := uuid.New()

	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", http.NoBody)
	w := httptest.NewRecorder()

	h.render(w, r, "ticket_list_item", pageData{
		Ticket:     &tickets.Ticket{ID: id, Description: "X"},
		ChildCount: 3,
	})
	body := w.Body.String()

	if !strings.Contains(body, `title="3 open children"`) {
		t.Fatalf("expected badge tooltip for ChildCount=3; got %q", body)
	}
	if !strings.Contains(body, ">3</span>") {
		t.Fatalf("expected badge text 3; got %q", body)
	}
}

// TestTicketListItem_ZeroChildCountHidesBadge verifies the zero case: no badge.
func TestTicketListItem_ZeroChildCountHidesBadge(t *testing.T) {
	t.Parallel()

	h := newTestHandlers(t, time.Now)
	id := uuid.New()

	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", http.NoBody)
	w := httptest.NewRecorder()

	h.render(w, r, "ticket_list_item", pageData{
		Ticket:     &tickets.Ticket{ID: id, Description: "X"},
		ChildCount: 0,
	})
	body := w.Body.String()

	if strings.Contains(body, "open children") {
		t.Fatalf("expected no child-count badge for ChildCount=0; got %q", body)
	}
}
```

- [ ] **Step 2: Run the tests to verify they fail**

Run:
```
just test -run 'TestTicketList_ChildCountBadge|TestTicketListItem_ChildCount|TestTicketListItem_ZeroChildCount' ./web/...
```
Expected: FAIL — the templates don't emit any `open children` badge yet, so the "contains tooltip" assertions fail.

- [ ] **Step 3: Update the templates**

In `web/templates/ticket_list.html`:

First, change the `ticket_list_item` definition to render the badge. Replace the existing block (lines 1-14) with:

```html
{{define "ticket_list_item"}}
<li id="ticket-{{.Ticket.ID}}" data-id="{{.Ticket.ID}}">
  <span class="drag-handle" aria-hidden="true">⠿</span>
  <input type="checkbox" {{if .Ticket.CompletedAt}}checked{{end}}
    hx-post="/tickets/{{.Ticket.ID}}/complete"
    hx-target="#ticket-{{.Ticket.ID}}"
    hx-swap="outerHTML">
  <a href="/tickets/{{.Ticket.ID}}" hx-get="/tickets/{{.Ticket.ID}}" hx-target="main" hx-push-url="true">
    <span class="ticket-description{{if .Ticket.CompletedAt}} completed{{end}}">{{.Ticket.Description}}</span>
    {{if .Ticket.Priority}}<span class="badge priority">P{{.Ticket.Priority}}</span>{{end}}
    {{if .Ticket.DueDate}}<span class="badge due">Due {{formatDate .Ticket.DueDate}}</span>{{end}}
    {{if gt .ChildCount 0}}<span class="badge children" title="{{.ChildCount}} open children">{{.ChildCount}}</span>{{end}}
  </a>
</li>
{{end}}
```

Then, change the `ticket_list` range (line 20) to pass the per-ticket count. Replace:

```html
  {{template "ticket_list_item" (dict "Ticket" .)}}
```

with:

```html
  {{template "ticket_list_item" (dict "Ticket" . "ChildCount" (index $.ChildCounts .ID))}}
```

(`index` on a nil/absent map key yields 0, so this is safe when `ChildCounts` is unset.)

- [ ] **Step 4: Run the tests to verify they pass**

Run:
```
just test -run 'TestTicketList_ChildCountBadge|TestTicketListItem_ChildCount|TestTicketListItem_ZeroChildCount' ./web/...
```
Expected: PASS (all three).

- [ ] **Step 5: Run the full web test package (guard against regressions)**

Run:
```
just test ./web/...
```
Expected: PASS — existing tests (e.g. completed-control rendering) still pass, since `.ChildCount` defaults to 0 and the badge is hidden.

- [ ] **Step 6: Commit**

```bash
git add web/templates/ticket_list.html web/child_count_render_internal_test.go
git commit -m "feat(web): render direct-child-count badge on ticket list items"
```

---

## Task 4: Wire counts into the handlers

**Files:**
- Modify: `web/handlers.go` (`rootTickets` ~line 154, `ticketDetail` ~line 180, `toggleComplete` ~line 480)

This connects `CountOpenChildren` to the page data so the badges populate with real numbers. The query path is covered by Task 1's integration test and verified end-to-end in Task 5.

- [ ] **Step 1: Populate counts in `rootTickets`**

In `web/handlers.go`, in `rootTickets`, replace the render block (currently):

```go
	openTix := filterOpen(tix)
	tickets.SortForDisplay(openTix, time.Now())

	h.render(w, r, "ticket_list_page.html", pageData{
		Title:   "Tickets",
		Tickets: openTix,
	})
```

with:

```go
	openTix := filterOpen(tix)
	tickets.SortForDisplay(openTix, time.Now())

	childCounts, err := tickets.CountOpenChildren(r.Context(), userID, ticketIDs(openTix))
	if err != nil {
		h.serverError(w, "counting children", err)

		return
	}

	h.render(w, r, "ticket_list_page.html", pageData{
		Title:       "Tickets",
		Tickets:     openTix,
		ChildCounts: childCounts,
	})
```

- [ ] **Step 2: Populate counts in `ticketDetail`**

In `ticketDetail`, after the `openChildren` / `SortForDisplay` lines and before building `data` (~line 205), add:

```go
	childCounts, err := tickets.CountOpenChildren(r.Context(), userID, ticketIDs(openChildren))
	if err != nil {
		h.serverError(w, "counting children", err)

		return
	}
```

Then add `ChildCounts: childCounts,` to the `data := pageData{...}` literal (~line 216):

```go
	data := pageData{
		Title:       ticket.Description,
		Ticket:      ticket,
		Tickets:     openChildren,
		ChildCounts: childCounts,
		Breadcrumbs: ancestors,
		RunningTime: runningTime,
	}
```

- [ ] **Step 3: Populate `ChildCount` in `toggleComplete`**

In `toggleComplete`, replace the final fragment-render block (currently):

```go
	fragment := "ticket_list_item"
	if completedControlRequest(r) {
		fragment = "ticket_completed_control"
	}

	h.render(w, r, fragment, pageData{Ticket: ticket})
```

with:

```go
	fragment := "ticket_list_item"
	if completedControlRequest(r) {
		fragment = "ticket_completed_control"
	}

	data := pageData{Ticket: ticket}
	if fragment == "ticket_list_item" {
		childCounts, errCount := tickets.CountOpenChildren(r.Context(), userID, []uuid.UUID{ticket.ID})
		if errCount != nil {
			h.serverError(w, "counting children", errCount)

			return
		}

		data.ChildCount = childCounts[ticket.ID]
	}

	h.render(w, r, fragment, data)
```

(`userID` is already in scope in `toggleComplete` — confirm the local variable name matches; it is set via `userIDFromRequest(r)` earlier in the handler.)

- [ ] **Step 4: Verify the package builds and all web tests pass**

Run:
```
just test ./web/...
```
Expected: PASS.

- [ ] **Step 5: Lint**

Run:
```
just lint
```
Expected: no new findings (every error from `CountOpenChildren` is checked; `ctx` is threaded via `r.Context()`).

- [ ] **Step 6: Commit**

```bash
git add web/handlers.go
git commit -m "feat(web): populate child counts in root, detail, and toggle handlers"
```

---

## Task 5: Manual end-to-end verification

**Files:** none (verification only).

**Environment note:** This task needs Postgres/podman (`just dev`), which is **not** available in the agent execution environment. It is a hand-off checklist for the user to run locally; the agent workflow stops after Task 4 + the final review.

- [ ] **Step 1: Start the dev stack and seed**

Run:
```
just dev
```
In another shell:
```
just seed
```

- [ ] **Step 2: Run the integration suite**

Run:
```
just test-integration ./...
```
Expected: PASS, including `TestCountOpenChildren`.

- [ ] **Step 3: Visually confirm in the browser**

Log in at `http://localhost:8080` as the dev user. Create a ticket with 2 children, then close one child.
- On the root list (`/`), the parent ticket shows a `1` badge with tooltip "1 open children".
- Open the parent's detail page; if its children themselves have sub-tickets, those counts show on the child rows.
- Toggling a list-row checkbox (complete) leaves the child-count badge intact.
- A ticket with no open children shows no badge.

- [ ] **Step 4: Run the full default test + lint one more time**

Run:
```
just test ./... && just lint
```
Expected: PASS, no new lint findings.

---

## Self-Review (completed during planning)

- **Spec coverage:** direct-children-only count (Task 1 SQL), "open = not closed" matching `filterOpen` (Task 1 note + SQL), both lists (Task 4 wires `rootTickets` + `ticketDetail`; shared template in Task 3), hide-when-zero (Task 3 `{{if gt .ChildCount 0}}` + test), badge + tooltip (Task 3 template + tests), no-N+1 grouped query (Task 1), toggle survives (Task 4 Step 3 + Task 3 single-fragment test). All covered.
- **Placeholder scan:** none — every code/test step has full content.
- **Type consistency:** `CountOpenChildren(ctx, uuid.UUID, []uuid.UUID) (map[uuid.UUID]int, error)` and `pageData.ChildCounts map[uuid.UUID]int` / `pageData.ChildCount int` are used consistently across Tasks 1-4; template reads `.ChildCount` (resolves as dict key in `ticket_list` and as struct field in `ticket_list_item`).
