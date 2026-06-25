package web

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// TestRenderStatusWritesStatus verifies renderStatus emits the chosen HTTP
// status while still writing the template body (render's default is 200).
func TestRenderStatusWritesStatus(t *testing.T) {
	t.Parallel()

	h := newTestHandlers(t, time.Now)

	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", http.NoBody)
	w := httptest.NewRecorder()

	h.renderStatus(w, r, http.StatusUnprocessableEntity, "healthz_body_unused", pageData{})

	if w.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusUnprocessableEntity)
	}

	// Error fragments must opt into the global htmx:beforeSwap hook.
	if got := w.Header().Get("X-Inline-Feedback"); got != "1" {
		t.Errorf("X-Inline-Feedback = %q, want %q for an error status", got, "1")
	}
}

// TestRenderStatusOKOmitsInlineFeedback verifies a 200 render does NOT set the
// swap opt-in header, so success responses follow HTMX's normal handling.
func TestRenderStatusOKOmitsInlineFeedback(t *testing.T) {
	t.Parallel()

	h := newTestHandlers(t, time.Now)

	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", http.NoBody)
	w := httptest.NewRecorder()

	h.renderStatus(w, r, http.StatusOK, "healthz_body_unused", pageData{})

	if got := w.Header().Get("X-Inline-Feedback"); got != "" {
		t.Errorf("X-Inline-Feedback = %q, want empty for a 200 status", got)
	}
}
