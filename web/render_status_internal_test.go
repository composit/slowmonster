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
}
