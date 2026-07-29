package web

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// TestPriorityPartial_OmitsNavHeader guards the doubled-header bug: the htmx
// fragment for a priority level must contain only the priority content, never
// the site header (navMarker is defined in handlers_reports_internal_test.go).
func TestPriorityPartial_OmitsNavHeader(t *testing.T) {
	t.Parallel()

	h := newTestHandlers(t, time.Now)

	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/priority/2", http.NoBody)
	w := httptest.NewRecorder()

	h.render(w, r, "priority_partial.html", pageData{
		Title:         "Priority",
		PriorityLevel: 2,
	})

	body := w.Body.String()
	if strings.Contains(body, navMarker) {
		t.Fatalf("partial unexpectedly contains nav header; got %q", body)
	}

	if !strings.Contains(body, "Priority 2") {
		t.Fatalf("partial missing priority heading; got %q", body)
	}
}

// TestPriorityPage_SingleNavHeader ensures the full page renders the header
// exactly once.
func TestPriorityPage_SingleNavHeader(t *testing.T) {
	t.Parallel()

	h := newTestHandlers(t, time.Now)

	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/priority/2", http.NoBody)
	w := httptest.NewRecorder()

	h.render(w, r, "priority_page.html", pageData{
		Title:         "Priority",
		PriorityLevel: 2,
	})

	body := w.Body.String()
	if n := strings.Count(body, navMarker); n != 1 {
		t.Fatalf("nav header count=%d want 1; got %q", n, body)
	}
}

// TestUnprioritizedPartial_OmitsNavHeader guards the doubled-header bug: the
// htmx fragment must contain only the page content, never the site header.
func TestUnprioritizedPartial_OmitsNavHeader(t *testing.T) {
	t.Parallel()

	h := newTestHandlers(t, time.Now)

	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/priority/unprioritized", http.NoBody)
	w := httptest.NewRecorder()

	h.render(w, r, "unprioritized_partial.html", pageData{Title: "Unprioritized"})

	body := w.Body.String()
	if strings.Contains(body, navMarker) {
		t.Fatalf("partial unexpectedly contains nav header; got %q", body)
	}

	if !strings.Contains(body, "Unprioritized") {
		t.Fatalf("partial missing heading; got %q", body)
	}

	if !strings.Contains(body, "No unprioritized tickets.") {
		t.Fatalf("partial missing empty state; got %q", body)
	}
}

// TestUnprioritizedPage_SingleNavHeader ensures the full page renders the
// header exactly once.
func TestUnprioritizedPage_SingleNavHeader(t *testing.T) {
	t.Parallel()

	h := newTestHandlers(t, time.Now)

	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/priority/unprioritized", http.NoBody)
	w := httptest.NewRecorder()

	h.render(w, r, "unprioritized_page.html", pageData{Title: "Unprioritized"})

	body := w.Body.String()
	if n := strings.Count(body, navMarker); n != 1 {
		t.Fatalf("nav header count=%d want 1; got %q", n, body)
	}
}

// TestPrioritiesListPage_UnprioritizedLink verifies the index links to the
// unprioritized page when the count is positive and omits it when zero.
func TestPrioritiesListPage_UnprioritizedLink(t *testing.T) {
	t.Parallel()

	h := newTestHandlers(t, time.Now)

	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/priority", http.NoBody)
	w := httptest.NewRecorder()

	h.render(w, r, "priorities_list_page.html", pageData{
		Title:              "Priorities",
		UnprioritizedCount: 3,
	})

	body := w.Body.String()
	if !strings.Contains(body, `href="/priority/unprioritized"`) {
		t.Fatalf("index missing unprioritized link; got %q", body)
	}

	if !strings.Contains(body, "(3)") {
		t.Fatalf("index missing unprioritized count; got %q", body)
	}

	w = httptest.NewRecorder()

	h.render(w, r, "priorities_list_page.html", pageData{Title: "Priorities"})

	if strings.Contains(w.Body.String(), "/priority/unprioritized") {
		t.Fatalf("index shows unprioritized link with zero count; got %q", w.Body.String())
	}
}
