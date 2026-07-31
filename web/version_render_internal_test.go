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

	if !strings.Contains(body, `class="app-version"`) {
		t.Fatalf("expected footer to contain the app-version element; got %q", body)
	}

	if !strings.Contains(body, version.Version) {
		t.Fatalf("expected footer to contain version %q; got %q", version.Version, body)
	}

	// BuildTime is unset in tests, so the separator must be absent.
	if strings.Contains(body, "·") {
		t.Fatalf("expected no build-time separator when BuildTime is empty; got %q", body)
	}
}
