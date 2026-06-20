package web

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"git.sr.ht/~mr_mattr/slowmonster/internal/tickets"
)

// TestSearchPage_EmptyQueryRendersForm verifies that rendering search_page.html
// with no query produces a 200 response containing the search form input.
// Uses h.render directly (same pattern as handlers_reports_internal_test.go) to
// avoid requiring a live database connection.
func TestSearchPage_EmptyQueryRendersForm(t *testing.T) {
	t.Parallel()

	h := newTestHandlers(t, time.Now)

	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/search", http.NoBody)
	w := httptest.NewRecorder()

	h.render(w, r, "search_page.html", pageData{Title: "Search", Query: ""})

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", w.Code)
	}

	body := w.Body.String()
	if !strings.Contains(body, `name="q"`) {
		t.Fatalf("body missing search input (name=\"q\"); got %q", body)
	}
}

// TestHighlightSnippet_EscapesThenSwaps verifies the XSS-safe escaping order:
// raw HTML in the source text must be escaped, and only the sentinel markers
// become <mark> tags.
func TestHighlightSnippet_EscapesThenSwaps(t *testing.T) {
	t.Parallel()

	// Construct a snippet that contains a raw <script> tag alongside a marked term.
	input := tickets.HighlightStart + "match" + tickets.HighlightEnd + " <script>alert(1)</script>"

	got := highlightSnippet(input)

	// The matched term must be wrapped in <mark>.
	if !strings.Contains(string(got), "<mark>match</mark>") {
		t.Errorf("missing <mark> wrap; got %q", got)
	}

	// The raw <script> tag must be escaped, not live HTML.
	if strings.Contains(string(got), "<script>") {
		t.Errorf("raw <script> leaked into output; got %q", got)
	}

	// The escaped form must appear in the output, proving the text was escaped
	// rather than silently dropped.
	if !strings.Contains(string(got), "&lt;script&gt;") {
		t.Errorf("escaped &lt;script&gt; missing from output; got %q", got)
	}
}
