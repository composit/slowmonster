package web

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"git.sr.ht/~mr_mattr/slowmonster/internal/version"
)

// TestFooter_ShowsVersion verifies the footer renders the app version line.
// It reads (never mutates) the version globals, so it can run in parallel.
func TestFooter_ShowsVersion(t *testing.T) {
	t.Parallel()

	h := newTestHandlers(t, time.Now)

	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", http.NoBody)
	w := httptest.NewRecorder()

	h.render(w, r, "footer", pageData{})
	body := w.Body.String()

	// BuildTime is unset in tests, so the element must contain the bare
	// version with no build-time suffix.
	if !strings.Contains(body, `<div class="app-version">`+version.Version+`</div>`) {
		t.Fatalf("expected footer to contain the app-version element with bare version (no build time); got %q", body)
	}
}
