# Full-text ticket search — design

**Date:** 2026-06-19
**Branch:** `fulltext-search`

## Goal

Add a full-text search function to the web UI that searches the `description`
and `notes` of all **non-closed** tickets (`closed_at IS NULL`) for the current
user. Use Postgres-native full-text search (stemming + relevance ranking) rather
than substring matching or an external search engine.

The same server-side search also replaces the existing `find_tickets` MCP tool's
in-memory substring filter, so Claude.ai search benefits from the indexed query.

## Approaches considered

- **Substring (ILIKE):** simplest, no schema change, but no stemming or ranking.
- **Trigram (pg_trgm):** fuzzy/typo-tolerant, indexed, but more than needed.
- **Postgres full-text (tsvector) — chosen:** word-based search with stemming
  (`running` matches `run`), relevance ranking, multi-word queries, all in
  Postgres. Best fit for personal-scale data without new infrastructure.

## Architecture

### 1. Database (migration `15_add_search_vector_to_tickets`)

Add a generated, stored `tsvector` column plus a GIN index:

```sql
ALTER TABLE tickets ADD COLUMN search_vector tsvector
  GENERATED ALWAYS AS (
    setweight(to_tsvector('english', description), 'A') ||
    setweight(to_tsvector('english', coalesce(notes, '')), 'B')
  ) STORED;

CREATE INDEX tickets_search_vector_idx ON tickets USING GIN (search_vector);
```

- **Generated/stored** rather than a trigger: Postgres maintains the column
  automatically on every insert/update; no trigger code to keep in sync. The
  expression is composed of `IMMUTABLE` functions (`to_tsvector` with a literal
  regconfig, `setweight`, `||`), which is required for a generated column.
- **Weighting:** `description` is weight `A`, `notes` is weight `B`, so title
  matches rank above note-only matches via `ts_rank`.
- A matching `15_..._down.sql` drops the index and column.

### 2. internal/tickets — `SearchTickets`

Mirrors the existing `TimeQuery` pattern in `internal/tickets/time.go`. One query
filters, ranks, and generates highlighted snippets:

```sql
SELECT <ticketColumns>,
       ts_headline('english', description, q,
                   'StartSel=<mark>, StopSel=</mark>') AS desc_snippet,
       ts_headline('english', notes, q,
                   'StartSel=<mark>, StopSel=</mark>')  AS notes_snippet
FROM tickets, websearch_to_tsquery('english', @q) q
WHERE user_id = @user_id
  AND closed_at IS NULL
  AND search_vector @@ q
ORDER BY ts_rank(search_vector, q) DESC
LIMIT @limit;
```

- **`websearch_to_tsquery`** is forgiving — supports `"quoted phrases"`, `OR`,
  `-negation`, and never errors on malformed input (unlike `to_tsquery`).
- Returns a `SearchResult` struct (`Ticket` + `DescSnippet` + `NotesSnippet`),
  since the snippets are not ticket columns. Snippet strings are
  `template.HTML`-safe because `ts_headline` only wraps matched terms with the
  configured `<mark>` tags; surrounding text is escaped at render time as usual.
- `ts_headline` runs only on the `LIMIT`-ed result rows, so its cost is bounded.
- A sibling helper (or the same function) returns just `[]Ticket` for the gRPC
  path, which does not need snippets.

Signature (per Go conventions, `ctx` first, errors checked):

```go
func SearchTickets(ctx context.Context, userID uuid.UUID, query string, limit int) ([]SearchResult, error)
```

A sensible default `limit` (e.g. 50 for web, 10 for the existing MCP default) is
applied when the caller passes 0.

### 3. API / gRPC + MCP

- **proto (`api/ticket.proto`):** extend `TicketQuery`:

  ```proto
  message TicketQuery {
    string user_id = 1;
    string search  = 2;
    int32  limit   = 3;
  }
  ```

  Regenerate with `just generate` (`protoc ... api/*.proto`).

- **`GetTickets` handler (`api/ticket_handler.go`):** when `search` is non-empty,
  call the internal search query (filtered to non-closed tickets) and stream the
  resulting `Ticket`s; otherwise keep the current `GetTicketsByUserID` behavior.
  No snippet fields cross gRPC.

- **`find_tickets` MCP tool (`internal/mcpserver/tickets.go`):** replace the
  current fetch-all-then-substring-filter-in-Go logic with passing `in.Query` and
  `in.Limit` into `TicketQuery`. Search now happens in Postgres, indexed and
  stemmed.

  **Behavior changes to call out in the tool description/jsonschema:**
  - now **excludes closed tickets** (previously included them), and
  - matches by **word stem** (full-text), not raw case-insensitive substring.

### 4. Web UI

- **Route:** `GET /search?q=...` registered in `web/server.go`, handler in
  `web/handlers.go` calling `tickets.SearchTickets` directly (the web layer
  already bypasses gRPC and uses `internal/tickets`).
- **Template `web/templates/search_page.html`:** a search box (text input
  submitting `q` via GET). With an empty/absent `q`, render just the box. With
  results, render each match as the ticket title (linking to
  `/tickets/{id}`) plus the `desc_snippet` / `notes_snippet` with matched terms
  highlighted by the `<mark>` tags from `ts_headline`. A "no results" message
  when the query matches nothing.
- Add a link to `/search` from the existing nav/header so it is reachable.

## Error handling

- `SearchTickets` wraps query errors with `fmt.Errorf("...: %w", err)`.
- Empty query string short-circuits to an empty result set (no DB call) in the
  web handler; the template shows just the search box.
- `websearch_to_tsquery` tolerates malformed input, so no user-facing query
  syntax errors are expected.

## Testing

Integration test (`-tags integrationTest`) in `internal/tickets`:

- **Stemming:** a ticket with `running` is found by query `run`.
- **Non-closed only:** a closed ticket whose description matches is excluded.
- **Ranking:** a ticket matching in `description` ranks above one matching only
  in `notes`.
- **Snippets:** results include `<mark>`-wrapped highlighted snippets.
- **Forgiving query:** a malformed/empty query does not error.

A web handler test covers the `/search` route rendering (box-only on empty `q`,
results list on a match).

## Scope / YAGNI

- Single `'english'` text-search config; no per-user language selection.
- No fuzzy/typo tolerance (`pg_trgm`) — not requested.
- Search covers tickets only, not times/amounts.
- Snippets are a web-only nicety; not exposed over gRPC/MCP.
