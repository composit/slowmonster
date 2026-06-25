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

//nolint:gocritic // hugeParam: pageData is passed by value to mirror render and let callers pass struct literals.
func renderTimeRow(t *testing.T, data pageData) string {
	t.Helper()

	h := newTestHandlers(t, time.Now)
	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", http.NoBody)
	w := httptest.NewRecorder()
	h.render(w, r, "time_row.html", data)

	return w.Body.String()
}

// TestTimeRow_AlwaysRendersInFlightControls verifies every row carries the
// in-flight affordances: a disabled-on-submit Save button and a "Saving…"
// indicator.
func TestTimeRow_AlwaysRendersInFlightControls(t *testing.T) {
	t.Parallel()

	start := time.Date(2026, 6, 24, 9, 0, 0, 0, time.UTC)
	body := renderTimeRow(t, pageData{Time: &tickets.Time{ID: uuid.New(), StartedAt: &start}})

	if !strings.Contains(body, `hx-disabled-elt="this"`) {
		t.Errorf("expected Save button to disable on submit; got %q", body)
	}

	if !strings.Contains(body, "Saving…") {
		t.Errorf("expected in-flight indicator; got %q", body)
	}

	if !strings.Contains(body, "htmx-indicator") {
		t.Errorf("expected htmx-indicator class on the in-flight marker; got %q", body)
	}

	if !strings.Contains(body, `hx-indicator="#time-`) {
		t.Errorf("expected hx-indicator wiring the button to the per-row saving span; got %q", body)
	}
}

// TestTimeRow_SavedMarker verifies the transient success marker renders only
// when Saved is set.
func TestTimeRow_SavedMarker(t *testing.T) {
	t.Parallel()

	start := time.Date(2026, 6, 24, 9, 0, 0, 0, time.UTC)
	id := uuid.New()

	with := renderTimeRow(t, pageData{Time: &tickets.Time{ID: id, StartedAt: &start}, Saved: true})
	if !strings.Contains(with, "Saved ✓") {
		t.Errorf("expected success marker when Saved=true; got %q", with)
	}

	without := renderTimeRow(t, pageData{Time: &tickets.Time{ID: id, StartedAt: &start}})
	if strings.Contains(without, "Saved ✓") {
		t.Errorf("did not expect success marker when Saved=false; got %q", without)
	}
}

// TestTimeRow_ErrorMarker verifies an inline error renders, takes precedence
// over the success marker, and leaves the row editable.
func TestTimeRow_ErrorMarker(t *testing.T) {
	t.Parallel()

	start := time.Date(2026, 6, 24, 9, 0, 0, 0, time.UTC)
	body := renderTimeRow(t, pageData{
		Time:  &tickets.Time{ID: uuid.New(), StartedAt: &start},
		Error: "ended_at must be after started_at",
		Saved: true, // Error must win over Saved.
	})

	if !strings.Contains(body, "ended_at must be after started_at") {
		t.Errorf("expected inline error text; got %q", body)
	}

	if !strings.Contains(body, `class="error`) {
		t.Errorf("expected .error styling on the inline error; got %q", body)
	}

	if strings.Contains(body, "Saved ✓") {
		t.Errorf("success marker must not show alongside an error; got %q", body)
	}

	if !strings.Contains(body, `type="datetime-local"`) {
		t.Errorf("error row must remain editable; got %q", body)
	}
}

// TestHead_AllowsErrorSwap verifies the head template installs the global
// htmx:beforeSwap hook so opted-in error fragments are swapped in (HTMX
// discards non-2xx by default), gated on the X-Inline-Feedback header so
// other app-wide 500s are left untouched.
func TestHead_AllowsErrorSwap(t *testing.T) {
	t.Parallel()

	h := newTestHandlers(t, time.Now)
	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", http.NoBody)
	w := httptest.NewRecorder()
	h.render(w, r, "head", pageData{})
	body := w.Body.String()

	if !strings.Contains(body, "htmx:beforeSwap") {
		t.Fatalf("expected global htmx:beforeSwap hook in head; got %q", body)
	}

	if !strings.Contains(body, "shouldSwap") {
		t.Fatalf("expected shouldSwap opt-in for error fragments; got %q", body)
	}

	if !strings.Contains(body, "X-Inline-Feedback") {
		t.Fatalf("expected the hook to gate on the X-Inline-Feedback header; got %q", body)
	}
}
