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
	HighlightStart = ""
	HighlightEnd   = ""
)

// defaultSearchLimit caps results when the caller passes a non-positive limit.
const defaultSearchLimit = 100

// SearchResult is a ticket that matched a full-text search, along with
// highlighted snippets of where the match occurred. Snippet strings contain
// HighlightStart/HighlightEnd markers around matched terms and are otherwise
// raw (unescaped) source text — callers rendering HTML must escape them.
type SearchResult struct {
	DescSnippet  string
	NotesSnippet string
	Ticket       Ticket
}

// searchRow is the row layout returned by the search query: every ticket
// column (collected into the embedded Ticket) plus the two snippet columns.
// The embedded Ticket must be listed first per embeddedstructfieldcheck.
//
//nolint:govet // fieldalignment: embedded Ticket kept first for readability; field order does not affect pgx RowToStructByName mapping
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
