# Full-text Ticket Search Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add Postgres full-text search over the `description` and `notes` of non-closed tickets, surfaced as a `/search` web page and powering the existing `find_tickets` MCP tool.

**Architecture:** A generated, stored `tsvector` column on `tickets` (weighted: description=A, notes=B) with a GIN index. A new `tickets.SearchTickets` runs `websearch_to_tsquery` filtering to `closed_at IS NULL`, ranks with `ts_rank`, and returns `ts_headline` snippets. The web `/search` handler calls it directly; the gRPC `GetTickets` handler and the `find_tickets` MCP tool route through a new `search` field on `TicketQuery`.

**Tech Stack:** Go, PostgreSQL (pgx/v5, named args), golang-migrate, gRPC/protobuf, Go `html/template` + `net/http` ServeMux, MCP (`github.com/modelcontextprotocol/...`).

**Security note baked into this plan:** `ts_headline` does NOT HTML-escape the source text — it only inserts the delimiter strings you give it. Rendering its raw output as HTML is an XSS vector. This plan uses private-use-area sentinel runes as `ts_headline` delimiters, then in Go escapes the whole snippet and swaps the sentinels for `<mark>`/`</mark>`, producing safe `template.HTML`.

**Conventions (from CLAUDE.md):** every func takes `ctx context.Context` first and threads it through; every returned error is checked and wrapped with `fmt.Errorf("...: %w", err)`; pgx queries use named args (`@name` + `pgx.NamedArgs`); logging via `slog`. Run `just lint` (golangci-lint + nilaway) and `just test` after each task; integration tests run with `just test-integration` and skip when their env config is absent.

---

## File Structure

- `internal/migrations/28_add_search_vector_to_tickets.up.sql` (create) — add generated `search_vector` column + GIN index.
- `internal/migrations/28_add_search_vector_to_tickets.down.sql` (create) — drop index + column.
- `internal/tickets/search.go` (create) — `SearchResult` type, sentinel constants, `SearchTickets`.
- `internal/tickets/search_integration_test.go` (create) — `integrationTest`-tagged DB test.
- `api/ticket.proto` (modify) — add `search` + `limit` fields to `TicketQuery`.
- `api/ticket.pb.go`, `api/ticket_grpc.pb.go` (regenerate) — via `just generate`.
- `api/ticket_handler.go` (modify) — `GetTickets` branches on `search`.
- `slowmo/client/tickets.go` (modify) — add `SearchTicketsCtx`.
- `internal/mcpserver/tickets.go` (modify) — `findTicketsHandler` calls server-side search.
- `internal/mcpserver/tickets_test.go` (modify) — assert `find_tickets` passes query through (fake-session unit test).
- `web/handlers.go` (modify) — add `Query`/`SearchResults` to `pageData`, add `searchPage` handler + `highlightSnippet` helper.
- `web/server.go` (modify) — register `GET /search`.
- `web/templates/search_page.html` (create) — search box + results with `<mark>` highlights.
- `web/templates/_nav.html` or the base layout (modify) — add a link to `/search`.
- `web/handlers_test.go` (modify, or create `web/search_test.go`) — httptest for `/search` rendering.

---

## Task 1: Database migration — `search_vector` column + GIN index

**Files:**
- Create: `internal/migrations/28_add_search_vector_to_tickets.up.sql`
- Create: `internal/migrations/28_add_search_vector_to_tickets.down.sql`

Migrations are embedded via `internal/migrations/embed.go` (`//go:embed *.sql`) and applied by `cmd/migrate` (golang-migrate, `iofs` source). The next free number is **28** (highest existing is `27_oauth_grants`).

- [ ] **Step 1: Write the up migration**

Create `internal/migrations/28_add_search_vector_to_tickets.up.sql`:

```sql
ALTER TABLE tickets ADD COLUMN search_vector tsvector
  GENERATED ALWAYS AS (
    setweight(to_tsvector('english', description), 'A') ||
    setweight(to_tsvector('english', coalesce(notes, '')), 'B')
  ) STORED;

CREATE INDEX tickets_search_vector_idx ON tickets USING GIN (search_vector);
```

- [ ] **Step 2: Write the down migration**

Create `internal/migrations/28_add_search_vector_to_tickets.down.sql`:

```sql
DROP INDEX IF EXISTS tickets_search_vector_idx;
ALTER TABLE tickets DROP COLUMN IF EXISTS search_vector;
```

- [ ] **Step 3: Verify the migration compiles into the binary**

The SQL is embedded, so a build proves the files are picked up.

Run: `just build`
Expected: builds `build/server`, `build/migrate`, `build/mcp` with no error.

- [ ] **Step 4: Apply against the dev database**

Bring up the dev DB and run migrations (the `dev` recipe runs the `migrate` compose service):

Run: `just dev` (Ctrl-C after the `server` service starts; the `migrate` service runs to completion before it)
Then confirm the column and index exist:

Run:
```bash
podman compose --file dev/docker-compose.yml exec -T db \
  psql -U slowmonster -d slowmonster -c '\d tickets' | grep -E 'search_vector|tickets_search_vector_idx'
```
Expected: a `search_vector | tsvector` row (generated) and the `tickets_search_vector_idx` GIN index are listed.

- [ ] **Step 5: Commit**

```bash
git add internal/migrations/28_add_search_vector_to_tickets.up.sql internal/migrations/28_add_search_vector_to_tickets.down.sql
git commit -m "feat(db): add generated search_vector column to tickets"
```

---

## Task 2: `tickets.SearchTickets` + integration test

**Files:**
- Create: `internal/tickets/search.go`
- Create: `internal/tickets/search_integration_test.go`

Mirror `GetTicketsByUserID` (`internal/tickets/ticket.go`) for query shape and the `ticketColumns` constant. `Ticket` is collected with `pgx.RowToStructByName`, so the snippet columns must be collected into a row struct that embeds `Ticket` plus the two snippet fields.

- [ ] **Step 1: Write the failing integration test**

Create `internal/tickets/search_integration_test.go`. It connects to a dev Postgres via env (skips if unset), seeds tickets through `CreateTicket`, and asserts search behavior. This follows the env-gated `integrationTest` convention used by `internal/mcpserver/integration_test.go`.

```go
//go:build integrationTest

package tickets_test

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"

	"git.sr.ht/~mr_mattr/slowmonster/internal/database"
	"git.sr.ht/~mr_mattr/slowmonster/internal/tickets"
)

// setupSearchDB connects database.Pool to the dev DB named by
// SLOWMONSTER_TEST_DATABASE_URL (e.g.
// "postgres://slowmonster:slowmonster@localhost:5432/slowmonster?sslmode=disable").
// The DB is expected to already have migrations applied (just dev runs them).
func setupSearchDB(ctx context.Context, t *testing.T) {
	t.Helper()

	dsn := os.Getenv("SLOWMONSTER_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("SLOWMONSTER_TEST_DATABASE_URL not set; skipping DB integration test")
	}

	if err := database.SetPoolFromURL(ctx, dsn); err != nil {
		t.Fatalf("connecting to test db: %v", err)
	}
}

func TestSearchTickets(t *testing.T) {
	ctx := context.Background()
	setupSearchDB(ctx, t)

	userID := uuid.New()

	// Unique token so the assertions don't collide with other rows.
	const token = "zqxwidget"

	openDesc, err := tickets.CreateTicket(ctx, userID, &tickets.Ticket{
		Description: "running the " + token + " deployment",
		Notes:       "",
	})
	if err != nil {
		t.Fatalf("create open desc ticket: %v", err)
	}

	openNotes, err := tickets.CreateTicket(ctx, userID, &tickets.Ticket{
		Description: "unrelated title",
		Notes:      "a note mentioning " + token,
	})
	if err != nil {
		t.Fatalf("create open notes ticket: %v", err)
	}

	closed, err := tickets.CreateTicket(ctx, userID, &tickets.Ticket{
		Description: "closed " + token + " ticket",
		Notes:      "",
	})
	if err != nil {
		t.Fatalf("create closed ticket: %v", err)
	}
	if err := tickets.CloseTicket(ctx, userID, closed.ID); err != nil {
		t.Fatalf("close ticket: %v", err)
	}

	// (a) stemming: query "run" matches "running"; (b) closed excluded.
	results, err := tickets.SearchTickets(ctx, userID, "run "+token, 50)
	if err != nil {
		t.Fatalf("SearchTickets: %v", err)
	}

	ids := map[uuid.UUID]bool{}
	for _, r := range results {
		ids[r.Ticket.ID] = true
	}
	if !ids[openDesc.ID] {
		t.Errorf("expected open description match %s in results", openDesc.ID)
	}
	if ids[closed.ID] {
		t.Errorf("closed ticket %s must be excluded", closed.ID)
	}

	// (c) ranking: description match ranks at or above notes-only match.
	rank := map[uuid.UUID]int{}
	for i, r := range results {
		rank[r.Ticket.ID] = i
	}
	if rank[openDesc.ID] > rank[openNotes.ID] {
		t.Errorf("description match should rank >= notes-only match: desc idx %d notes idx %d",
			rank[openDesc.ID], rank[openNotes.ID])
	}

	// (d) snippets: the matching token is wrapped in the highlight sentinels.
	var descRes *tickets.SearchResult
	for i := range results {
		if results[i].Ticket.ID == openDesc.ID {
			descRes = &results[i]
		}
	}
	if descRes == nil {
		t.Fatal("missing description result for snippet assertion")
	}
	if !strings.Contains(descRes.DescSnippet, tickets.HighlightStart) ||
		!strings.Contains(descRes.DescSnippet, tickets.HighlightEnd) {
		t.Errorf("desc snippet missing highlight sentinels: %q", descRes.DescSnippet)
	}
}
```

Note: this test references three things that must exist — `tickets.SearchTickets`, `tickets.SearchResult` (with `Ticket`, `DescSnippet`), `tickets.HighlightStart`/`HighlightEnd`, plus helpers `database.SetPoolFromURL`, `tickets.CloseTicket`. `CreateTicket` already exists. The next steps create the missing pieces. If `CloseTicket` has a different name in this codebase, grep `internal/tickets` for the close function (it sets `closed_at`) and use that; the test only needs a closed ticket.

- [ ] **Step 2: Add a URL-based pool helper (if absent)**

Check whether a URL connector exists: `grep -rn "func SetPool" internal/database`. `SetPool(ctx, *Config)` exists; add a URL variant in `internal/database/database.go`:

```go
// SetPoolFromURL connects to the database using a libpq/URL DSN and sets the
// global pool. Useful for tests that target an already-migrated database.
func SetPoolFromURL(ctx context.Context, dsn string) error {
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		return fmt.Errorf("failed connecting to the database: %w", err)
	}

	Pool = pool

	return nil
}
```

- [ ] **Step 3: Run the test to verify it fails**

Run: `SLOWMONSTER_TEST_DATABASE_URL='postgres://slowmonster:slowmonster@localhost:5432/slowmonster?sslmode=disable' just test-integration -run TestSearchTickets ./internal/tickets/`
Expected: compile failure — `undefined: tickets.SearchTickets`, `tickets.SearchResult`, `tickets.HighlightStart`. (Ensure `just dev` from Task 1 left the DB up.)

- [ ] **Step 4: Implement `SearchTickets`**

Create `internal/tickets/search.go`:

```go
package tickets

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"git.sr.ht/~mr_mattr/slowmonster/internal/database"
)

// HighlightStart and HighlightEnd are Unicode private-use-area runes used as
// ts_headline delimiters. They are vanishingly unlikely to appear in user text,
// so the web layer can safely HTML-escape a snippet and then swap these markers
// for <mark>/</mark> tags. ts_headline does NOT escape source text, so a literal
// HTML tag delimiter here would be an XSS vector — hence the sentinels.
const (
	HighlightStart = "\ue000" // U+E000 private-use sentinel
	HighlightEnd   = "\ue001" // U+E001 private-use sentinel
)

// defaultSearchLimit caps results when the caller passes a non-positive limit.
const defaultSearchLimit = 100

// SearchResult is a ticket that matched a full-text search, along with
// highlighted snippets of where the match occurred. Snippet strings contain
// HighlightStart/HighlightEnd markers around matched terms and are otherwise
// raw (unescaped) source text — callers rendering HTML must escape them.
type SearchResult struct {
	Ticket       Ticket `db:"-"`
	DescSnippet  string `db:"desc_snippet"`
	NotesSnippet string `db:"notes_snippet"`
}

// searchRow is the row layout returned by the search query: every ticket
// column (collected into the embedded Ticket) plus the two snippet columns.
type searchRow struct {
	Ticket
	DescSnippet  string `db:"desc_snippet"`
	NotesSnippet string `db:"notes_snippet"`
}

// SearchTickets returns the user's non-closed tickets whose description or notes
// match query, ranked by relevance (description weighted above notes), each with
// highlighted snippets. query is parsed with websearch_to_tsquery, which is
// forgiving and never errors on malformed input. A non-positive limit defaults
// to defaultSearchLimit.
func SearchTickets(ctx context.Context, userID uuid.UUID, query string, limit int) ([]SearchResult, error) {
	if limit <= 0 {
		limit = defaultSearchLimit
	}

	const headlineOpts = "StartSel=" + HighlightStart + ", StopSel=" + HighlightEnd + ", HighlightAll=TRUE"

	sql := `SELECT ` + ticketColumns + `,
		ts_headline('english', description, q, @opts) AS desc_snippet,
		ts_headline('english', notes, q, @opts) AS notes_snippet
		FROM tickets, websearch_to_tsquery('english', @query) q
		WHERE user_id = @user_id
		  AND closed_at IS NULL
		  AND search_vector @@ q
		ORDER BY ts_rank(search_vector, q) DESC
		LIMIT @limit`

	rows, err := database.Pool.Query(ctx, sql, pgx.NamedArgs{
		"user_id": userID,
		"query":   query,
		"opts":    headlineOpts,
		"limit":   limit,
	})
	if err != nil {
		return nil, fmt.Errorf("error searching tickets: %w", err)
	}

	collected, err := pgx.CollectRows(rows, pgx.RowToStructByName[searchRow])
	if err != nil {
		return nil, fmt.Errorf("error collecting search rows: %w", err)
	}

	results := make([]SearchResult, len(collected))
	for i := range collected {
		results[i] = SearchResult{
			Ticket:       collected[i].Ticket,
			DescSnippet:  collected[i].DescSnippet,
			NotesSnippet: collected[i].NotesSnippet,
		}
	}

	return results, nil
}
```

Note on `RowToStructByName[searchRow]`: it maps `db` tags across the embedded `Ticket` fields plus `desc_snippet`/`notes_snippet`. The `ticketColumns` constant already lists every ticket column with matching `db` tags. If pgx rejects the embedded-struct mapping, fall back to `RowToStructByNameLax` or split into a manual `pgx.CollectRows` with a `RowTo` func; verify by running the Step 5 test.

- [ ] **Step 5: Run the test to verify it passes**

Run: `SLOWMONSTER_TEST_DATABASE_URL='postgres://slowmonster:slowmonster@localhost:5432/slowmonster?sslmode=disable' just test-integration -run TestSearchTickets ./internal/tickets/`
Expected: PASS.

- [ ] **Step 6: Confirm the non-integration build still passes and lints**

Run: `just test ./internal/tickets/ && just lint`
Expected: PASS (the integration test is excluded without the tag; `search.go` compiles and lints clean).

- [ ] **Step 7: Commit**

```bash
git add internal/tickets/search.go internal/tickets/search_integration_test.go internal/database/database.go
git commit -m "feat(tickets): add SearchTickets full-text query with highlighted snippets"
```

---

## Task 3: Add `search` + `limit` to the `TicketQuery` proto

**Files:**
- Modify: `api/ticket.proto`
- Regenerate: `api/ticket.pb.go`, `api/ticket_grpc.pb.go`

- [ ] **Step 1: Edit the proto message**

In `api/ticket.proto`, replace:

```proto
message TicketQuery {
  string user_id = 1;
}
```

with:

```proto
message TicketQuery {
  string user_id = 1;
  string search = 2;
  int32 limit = 3;
}
```

- [ ] **Step 2: Regenerate Go code**

Run: `just generate`
Expected: no output; `api/ticket.pb.go` now has `GetSearch()` and `GetLimit()` on `*TicketQuery`.

- [ ] **Step 3: Verify it builds**

Run: `just build`
Expected: builds with no error.

- [ ] **Step 4: Commit**

```bash
git add api/ticket.proto api/ticket.pb.go api/ticket_grpc.pb.go
git commit -m "feat(api): add search and limit fields to TicketQuery"
```

---

## Task 4: Route search through gRPC `GetTickets` + client session

**Files:**
- Modify: `api/ticket_handler.go` (`GetTickets`, currently ignores its query arg)
- Modify: `slowmo/client/tickets.go` (add `SearchTicketsCtx`)

- [ ] **Step 1: Branch `GetTickets` on the search field**

In `api/ticket_handler.go`, the handler signature currently discards the query (`_ *TicketQuery`). Name it and branch. Replace the existing `GetTickets` body:

```go
// GetTickets lists a user's tickets. When the query carries a non-empty search
// string, it returns only non-closed tickets matching that full-text query,
// ranked by relevance; otherwise it returns all of the user's tickets.
func (s *Server) GetTickets(q *TicketQuery, stream TicketServ_GetTicketsServer) error {
	ctx := stream.Context()

	id, err := getUserIDFromContext(ctx)
	if err != nil {
		return err
	}

	if search := q.GetSearch(); search != "" {
		results, searchErr := tickets.SearchTickets(ctx, id, search, int(q.GetLimit()))
		if searchErr != nil {
			return fmt.Errorf("searching tickets: %w", searchErr)
		}

		for i := range results {
			if sendErr := stream.Send(ticketToA(&results[i].Ticket)); sendErr != nil {
				return fmt.Errorf("sending ticket: %w", sendErr)
			}
		}

		return nil
	}

	t, err := tickets.GetTicketsByUserID(ctx, id)
	if err != nil {
		return fmt.Errorf("getting tickets by user ID: %w", err)
	}

	for i := range t {
		if sendErr := stream.Send(ticketToA(&t[i])); sendErr != nil {
			return fmt.Errorf("sending ticket: %w", sendErr)
		}
	}

	return nil
}
```

- [ ] **Step 2: Add `SearchTicketsCtx` to the client session**

In `slowmo/client/tickets.go` (alongside `GetTicketsCtx`, which builds `&api.TicketQuery{}`), add:

```go
// SearchTicketsCtx returns the user's non-closed tickets matching a full-text
// query, ranked by relevance and capped at limit (0 = server default).
func (s *Session) SearchTicketsCtx(ctx context.Context, query string, limit int) ([]*api.Ticket, error) {
	stream, err := s.tickets.GetTickets(ctx, &api.TicketQuery{
		Search: query,
		Limit:  int32(limit),
	})
	if err != nil {
		return nil, fmt.Errorf("starting ticket search stream: %w", err)
	}

	var out []*api.Ticket
	for {
		t, recvErr := stream.Recv()
		if errors.Is(recvErr, io.EOF) {
			break
		}
		if recvErr != nil {
			return nil, fmt.Errorf("receiving ticket: %w", recvErr)
		}

		out = append(out, t)
	}

	return out, nil
}
```

Note: match the imports and the exact receive-loop style already used by `GetTicketsCtx` in this file (it already imports `io`, `errors`, and `fmt` or equivalents — reuse them; do not duplicate). If `GetTicketsCtx` uses a helper to drain the stream, call that helper instead of re-implementing the loop.

- [ ] **Step 3: Build and lint**

Run: `just build && just lint`
Expected: PASS.

- [ ] **Step 4: Run unit tests**

Run: `just test`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add api/ticket_handler.go slowmo/client/tickets.go
git commit -m "feat(api): serve full-text search through GetTickets and client session"
```

---

## Task 5: Point the `find_tickets` MCP tool at server-side search

**Files:**
- Modify: `internal/mcpserver/tickets.go` (`findTicketsHandler`)
- Modify: `internal/mcpserver/tickets_test.go`

The current handler fetches ALL tickets via `sess.GetTicketsCtx` and substring-filters in Go. Replace that with the indexed server-side search. **Behavior change** to document in the tool schema: now excludes closed tickets and matches by word stem, not raw substring.

- [ ] **Step 1: Update the handler to use `SearchTicketsCtx`**

In `internal/mcpserver/tickets.go`, replace the body of the returned closure in `findTicketsHandler` (the part from the `sess.GetTicketsCtx` call through the filter loop) with:

```go
		sess, err := getSession(ctx)
		if err != nil {
			return nil, FindTicketsOutput{}, internalErr(err)
		}

		matched, err := sess.SearchTicketsCtx(ctx, in.Query, in.Limit)
		if err != nil {
			return nil, FindTicketsOutput{}, GRPCStatusToMCPError(err)
		}

		out := FindTicketsOutput{}
		for _, t := range matched {
			out.Tickets = append(out.Tickets, ticketToListItem(t))
		}

		return summaryResult(formatTicketList(out.Tickets)), out, nil
```

Keep the existing `requireScope(ctx, "slowmo.read")` check and the `if in.Limit <= 0 { in.Limit = defaultFindLimit }` default above this block. Remove the now-unused `strings` import only if nothing else in the file uses it (check first).

- [ ] **Step 2: Update the tool's input-schema description**

In the `FindTicketsInput` struct (same file), update the `Query` field's jsonschema tag to reflect the new semantics:

```go
type FindTicketsInput struct {
	Query string `json:"query" jsonschema:"full-text search (word-stemmed) over the description and notes of non-closed tickets"`
	Limit int    `json:"limit,omitempty" jsonschema:"max results (default 10)"`
}
```

- [ ] **Step 3: Write/adjust the handler test**

`internal/mcpserver/tickets_test.go` currently registers tools with an empty `&client.Session{}` to exercise schema generation. Add a focused test that the tool is registered and its input schema mentions non-closed search. Append:

```go
func TestFindTicketsSchemaDescribesNonClosed(t *testing.T) {
	var in mcpserver.FindTicketsInput
	_ = in // compile-time guard that the type still exists

	// The jsonschema description is the contract surfaced to the model; assert
	// it advertises the non-closed, full-text behavior.
	const want = "non-closed"
	field, ok := reflect.TypeOf(in).FieldByName("Query")
	if !ok {
		t.Fatal("FindTicketsInput.Query field missing")
	}
	if tag := field.Tag.Get("jsonschema"); !strings.Contains(tag, want) {
		t.Errorf("Query jsonschema tag %q does not mention %q", tag, want)
	}
}
```

This requires `FindTicketsInput` to be exported from the test's perspective. If it is unexported, add an alias in `internal/mcpserver/export_test.go` (which already re-exports internals for tests):

```go
// FindTicketsInput is re-exported for tests.
type FindTicketsInput = findTicketsInput
```

(Use the actual unexported type name — grep `internal/mcpserver/tickets.go` for the input struct; if it is already exported as `FindTicketsInput`, skip the alias and reference it directly.) Add `reflect` and `strings` to the test file imports as needed.

- [ ] **Step 4: Run the test to verify it fails, then passes**

Run: `just test ./internal/mcpserver/`
Expected: FAIL before Step 2's tag change is in place (description lacks "non-closed"), PASS after.

- [ ] **Step 5: Build, lint, full unit test**

Run: `just build && just lint && just test`
Expected: PASS.

- [ ] **Step 6: Commit**

```bash
git add internal/mcpserver/tickets.go internal/mcpserver/tickets_test.go internal/mcpserver/export_test.go
git commit -m "feat(mcp): back find_tickets with server-side full-text search"
```

---

## Task 6: Web `/search` page with highlighted results

**Files:**
- Modify: `web/handlers.go` (add `Query` + `SearchResults` to `pageData`; add `searchPage` handler + `highlightSnippet` helper + a `searchResultView` type)
- Modify: `web/server.go` (register route)
- Create: `web/templates/search_page.html`
- Modify: the base layout / nav partial (add a `/search` link)
- Modify/Create: `web/handlers_test.go` or `web/search_test.go`

The web layer already calls `internal/tickets` directly and gets `userID` via `userIDFromRequest(r)`; it renders via `h.render(w, r, name, pageData{...})`.

- [ ] **Step 1: Add view types and pageData fields**

In `web/handlers.go`, add to the `pageData` struct (alongside `Tickets []tickets.Ticket`):

```go
	Query         string
	SearchResults []searchResultView
```

And define the view type and the safe-highlight helper near the other web helpers:

```go
// searchResultView is a search hit prepared for rendering: the ticket plus
// snippet HTML with matched terms wrapped in <mark>.
type searchResultView struct {
	Ticket       tickets.Ticket
	DescSnippet  template.HTML
	NotesSnippet template.HTML
}

// highlightSnippet converts a ts_headline snippet (raw source text with
// tickets.HighlightStart/HighlightEnd sentinels around matches) into safe HTML:
// the whole string is HTML-escaped first, then the escaped sentinels are
// swapped for <mark>/</mark>. This prevents source text like "<script>" from
// being rendered as live HTML.
func highlightSnippet(s string) template.HTML {
	escaped := template.HTMLEscapeString(s)
	escaped = strings.ReplaceAll(escaped, template.HTMLEscapeString(tickets.HighlightStart), "<mark>")
	escaped = strings.ReplaceAll(escaped, template.HTMLEscapeString(tickets.HighlightEnd), "</mark>")

	return template.HTML(escaped) //nolint:gosec // sentinels are the only markup; all source text is escaped above
}
```

Confirm `html/template` and `strings` are imported in `web/handlers.go` (the package already uses `template.Template` per the `tmpl` field, so `html/template` is present).

Note: `template.HTMLEscapeString` of the private-use sentinel runes returns the runes unchanged (they are not HTML-special), so the `ReplaceAll` needles are effectively the literal sentinels — correct and robust either way.

- [ ] **Step 2: Add the `searchPage` handler**

In `web/handlers.go`:

```go
// searchPage renders the full-text search box and, when a query is present,
// the matching non-closed tickets with highlighted snippets.
func (h *handlers) searchPage(w http.ResponseWriter, r *http.Request) {
	userID := userIDFromRequest(r)
	query := strings.TrimSpace(r.URL.Query().Get("q"))

	data := pageData{Title: "Search", Query: query}

	if query != "" {
		results, err := tickets.SearchTickets(r.Context(), userID, query, 0)
		if err != nil {
			h.serverError(w, "searching tickets", err)

			return
		}

		data.SearchResults = make([]searchResultView, len(results))
		for i := range results {
			data.SearchResults[i] = searchResultView{
				Ticket:       results[i].Ticket,
				DescSnippet:  highlightSnippet(results[i].DescSnippet),
				NotesSnippet: highlightSnippet(results[i].NotesSnippet),
			}
		}
	}

	h.render(w, r, "search_page.html", data)
}
```

- [ ] **Step 3: Register the route**

In `web/server.go`, in the authenticated block (next to `GET /priority`), add:

```go
	mux.Handle("GET /search", h.requireAuth(http.HandlerFunc(h.searchPage)))
```

- [ ] **Step 4: Create the template**

Create `web/templates/search_page.html`. Match the existing templates' layout blocks — open `web/templates/ticket_list_page.html` and copy its `{{ define ... }}` / base-layout wrapper, then fill the content. Concretely:

```html
{{ define "title" }}Search{{ end }}
{{ define "content" }}
<h1>Search</h1>
<form method="GET" action="/search">
  <input type="search" name="q" value="{{ .Query }}" placeholder="Search descriptions and notes" autofocus>
  <button type="submit">Search</button>
</form>

{{ if .Query }}
  {{ if .SearchResults }}
    <ul class="search-results">
      {{ range .SearchResults }}
        <li>
          <a href="/tickets/{{ .Ticket.ID }}">{{ .DescSnippet }}</a>
          {{ if .NotesSnippet }}<p class="snippet-notes">{{ .NotesSnippet }}</p>{{ end }}
        </li>
      {{ end }}
    </ul>
  {{ else }}
    <p>No matching tickets.</p>
  {{ end }}
{{ end }}
{{ end }}
```

Important: the block names (`title`, `content`) and any `{{ template "base" . }}` wiring MUST match what the other page templates use. Read `web/templates/ticket_list_page.html` first and mirror its exact `define`/`template` structure; the snippet above assumes a `content`/`title` block layout and must be adjusted to the real layout. `.DescSnippet` and `.NotesSnippet` are `template.HTML`, so the `<mark>` tags render rather than being escaped.

- [ ] **Step 5: Add a nav link**

Find the shared header/nav (grep templates for the link to `/priority` or `/reports`, e.g. `grep -rn '/reports' web/templates`). In that same nav list, add:

```html
<a href="/search">Search</a>
```

- [ ] **Step 6: Write the handler test**

Add to `web/handlers_test.go` (or create `web/search_test.go`, matching the package + test helpers already used for handler tests — grep for an existing handler test like `TestRootTickets` to copy its request/auth setup):

```go
func TestSearchPage_EmptyQueryRendersBox(t *testing.T) {
	// Reuse this package's existing handler-test harness (authed request +
	// rendered handlers). Mirror the setup used by the root tickets handler test.
	h := newTestHandlers(t) // <- use the actual constructor used in this package's tests

	req := authedRequest(t, http.MethodGet, "/search") // <- use the package's auth helper
	rec := httptest.NewRecorder()

	h.searchPage(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, `name="q"`) {
		t.Errorf("expected search input in body, got: %s", body)
	}
}
```

This test must be adapted to the package's real test helpers (`newTestHandlers`/`authedRequest` are placeholders for whatever the existing handler tests use). It deliberately avoids the DB by using an empty query, so no Postgres is needed. If the package has no unit-level handler harness and only tests via a full server, instead add the assertion to the existing server-level test that exercises authenticated GET routes.

- [ ] **Step 7: Run tests, build, lint**

Run: `just test ./web/ && just build && just lint`
Expected: PASS.

- [ ] **Step 8: Manual end-to-end check against dev**

Run `just dev`, log in, create a ticket whose description contains a distinctive word, visit `/search?q=<word>`, and confirm the ticket appears with the word highlighted; confirm a closed ticket with the same word does NOT appear.

- [ ] **Step 9: Commit**

```bash
git add web/handlers.go web/server.go web/templates/search_page.html web/templates/ web/handlers_test.go
git commit -m "feat(web): add /search full-text search page with highlighted results"
```

---

## Final verification

- [ ] Run the complete unit suite: `just test` → PASS.
- [ ] Run linters: `just lint` → clean.
- [ ] Run the integration test against dev: `SLOWMONSTER_TEST_DATABASE_URL=... just test-integration -run TestSearchTickets ./internal/tickets/` → PASS.
- [ ] Manual: `/search` highlights matches, excludes closed tickets; `find_tickets` MCP tool returns stemmed, non-closed matches.
- [ ] Confirm no stray debug logging; `slog` used for any added logs.

---

## Spec coverage check

- Postgres tsvector + GIN, weighted description/notes → Task 1.
- `websearch_to_tsquery`, non-closed filter, `ts_rank` ordering, `ts_headline` snippets → Task 2.
- proto `search`/`limit` + regenerate → Task 3.
- gRPC `GetTickets` branch + client method → Task 4.
- `find_tickets` MCP server-side search + documented behavior change → Task 5.
- `/search` web route, page, highlighted (XSS-safe) results, nav link → Task 6.
- Integration test for stemming / non-closed / ranking / snippets → Task 2; web + MCP unit tests → Tasks 5–6.
- YAGNI: `'english'` only, no pg_trgm, tickets only, snippets web-only → honored (no tasks add these).
