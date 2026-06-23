package web

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// TestBottomNav_ActiveTab verifies the active section gets aria-current="page"
// and the others do not.
func TestBottomNav_ActiveTab(t *testing.T) {
	t.Parallel()

	h := newTestHandlers(t, time.Now)

	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", http.NoBody)
	w := httptest.NewRecorder()

	h.render(w, r, "bottomnav", pageData{ActiveNav: "reports"})
	body := w.Body.String()

	if !strings.Contains(body, `href="/reports" aria-current="page"`) {
		t.Fatalf("expected Reports tab to be aria-current; got %q", body)
	}
	if got := strings.Count(body, `aria-current="page"`); got != 1 {
		t.Fatalf("expected exactly one current tab, got %d; body=%q", got, body)
	}
	for _, href := range []string{`href="/"`, `href="/reports"`, `href="/priority"`, `href="/search"`} {
		if !strings.Contains(body, href) {
			t.Fatalf("expected nav to contain %s; got %q", href, body)
		}
	}
}
