package web

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"git.sr.ht/~mr_mattr/slowmonster/internal/tickets"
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

func TestUnstartedPartial_ShowsPriorityBadge(t *testing.T) {
	t.Parallel()

	h := newTestHandlers(t, time.Now)

	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/priority/unstarted", http.NoBody)
	w := httptest.NewRecorder()

	priority := int64(3)
	prioritized := tickets.Ticket{ID: uuid.New(), Description: "landing at P3", Priority: &priority}
	plain := tickets.Ticket{ID: uuid.New(), Description: "no landing priority"}

	h.render(w, r, "unstarted_partial.html", pageData{
		Title:        "Unstarted",
		PriorityRows: []priorityRow{{Ticket: prioritized}, {Ticket: plain}},
	})

	body := w.Body.String()

	if !strings.Contains(body, `<span class="badge priority">P3</span>`) {
		t.Errorf("partial missing priority badge; got %q", body)
	}

	if n := strings.Count(body, "badge priority"); n != 1 {
		t.Errorf("badge count=%d want 1 (no badge for unprioritized row); got %q", n, body)
	}
}

func TestUnstartedPartial_RendersRows(t *testing.T) {
	t.Parallel()

	h := newTestHandlers(t, time.Now)

	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/priority/unstarted", http.NoBody)
	w := httptest.NewRecorder()

	child := tickets.Ticket{ID: uuid.New(), Description: "future ticket"}

	h.render(w, r, "unstarted_partial.html", pageData{
		Title:        "Unstarted",
		PriorityRows: []priorityRow{{Ticket: child}},
	})

	body := w.Body.String()

	for _, want := range []string{"future ticket", "/tickets/" + child.ID.String()} {
		if !strings.Contains(body, want) {
			t.Errorf("partial missing %q; got %q", want, body)
		}
	}

	if strings.Contains(body, "No unstarted tickets.") {
		t.Errorf("empty state rendered despite rows; got %q", body)
	}
}

func TestUnstartedSwap_IncludesOOBTitle(t *testing.T) {
	t.Parallel()

	h := newTestHandlers(t, time.Now)

	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/priority/unstarted", http.NoBody)
	w := httptest.NewRecorder()

	h.render(w, r, "unstarted_swap", pageData{Title: "Unstarted"})

	body := w.Body.String()
	if !strings.Contains(body, `hx-swap-oob="true"`) {
		t.Fatalf("swap missing oob title; got %q", body)
	}
}

func TestPrioritiesListPage_UnstartedLink(t *testing.T) {
	t.Parallel()

	h := newTestHandlers(t, time.Now)

	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/priority", http.NoBody)
	w := httptest.NewRecorder()

	h.render(w, r, "priorities_list_page.html", pageData{
		Title:          "Priorities",
		UnstartedCount: 2,
	})

	body := w.Body.String()

	if !strings.Contains(body, "/priority/unstarted") {
		t.Errorf("index missing unstarted link; got %q", body)
	}

	if !strings.Contains(body, "(2)") {
		t.Errorf("index missing unstarted count; got %q", body)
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

func TestPrioritiesListPage_UnstartedAfterUnprioritized(t *testing.T) {
	t.Parallel()

	h := newTestHandlers(t, time.Now)

	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/priority", http.NoBody)
	w := httptest.NewRecorder()

	h.render(w, r, "priorities_list_page.html", pageData{
		Title:              "Priorities",
		UnprioritizedCount: 1,
		UnstartedCount:     2,
	})

	body := w.Body.String()

	unprioritized := strings.Index(body, "/priority/unprioritized")
	unstarted := strings.Index(body, "/priority/unstarted")

	if unprioritized == -1 || unstarted == -1 {
		t.Fatalf("expected both links present; got %q", body)
	}

	if unprioritized > unstarted {
		t.Errorf("expected Unprioritized link before Unstarted; got %q", body)
	}
}

func TestPrioritiesListPage_OmitsUnstartedWhenZero(t *testing.T) {
	t.Parallel()

	h := newTestHandlers(t, time.Now)

	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/priority", http.NoBody)
	w := httptest.NewRecorder()

	h.render(w, r, "priorities_list_page.html", pageData{
		Title:              "Priorities",
		UnprioritizedCount: 1,
	})

	if body := w.Body.String(); strings.Contains(body, "/priority/unstarted") {
		t.Errorf("unstarted link rendered despite zero count; got %q", body)
	}
}

// TestPriorityPartial_RendersDraggableRows pins the drag contract: each row
// exposes data-id + a drag handle, wrapped in a .priority-row-body so drag.js
// (SortableJS) can reorder it and the vertical breadcrumb/link layout survives.
func TestPriorityPartial_RendersDraggableRows(t *testing.T) {
	t.Parallel()

	h := newTestHandlers(t, time.Now)

	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/priority/2", http.NoBody)
	w := httptest.NewRecorder()

	tk := tickets.Ticket{ID: uuid.New(), Description: "reorder me"}

	h.render(w, r, "priority_partial.html", pageData{
		Title:         "Priority",
		PriorityLevel: 2,
		PriorityRows:  []priorityRow{{Ticket: tk}},
	})

	body := w.Body.String()

	for _, want := range []string{
		`data-id="` + tk.ID.String() + `"`,
		`class="drag-handle"`,
		`priority-row-body`,
		"reorder me",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("priority partial missing %q; got %q", want, body)
		}
	}
}

// TestUnstartedPage_SingleNavHeader ensures the full page renders the
// header exactly once.
func TestUnstartedPage_SingleNavHeader(t *testing.T) {
	t.Parallel()

	h := newTestHandlers(t, time.Now)

	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/priority/unstarted", http.NoBody)
	w := httptest.NewRecorder()

	h.render(w, r, "unstarted_page.html", pageData{Title: "Unstarted"})

	body := w.Body.String()
	if n := strings.Count(body, navMarker); n != 1 {
		t.Fatalf("nav header count=%d want 1; got %q", n, body)
	}
}
