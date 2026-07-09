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

// TestTicketClosedControl_RendersError verifies the close control shows the
// refusal message when pageData.Error is set, and leaves the checkbox
// unchecked (the close was not persisted).
func TestTicketClosedControl_RendersError(t *testing.T) {
	t.Parallel()

	h := newTestHandlers(t, time.Now)

	id := uuid.New()
	msg := tickets.ErrCannotCloseRecurring.Error()
	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/tickets/"+id.String(), http.NoBody)
	w := httptest.NewRecorder()

	h.render(w, r, "ticket_closed_control", pageData{Ticket: &tickets.Ticket{ID: id}, Error: msg})

	body := w.Body.String()
	if !strings.Contains(body, msg) {
		t.Fatalf("body missing error %q; got %q", msg, body)
	}

	wants := []string{
		`hx-post="/tickets/` + id.String() + `/close"`,
		`hx-target="#ticket-closed-` + id.String() + `"`,
	}
	for _, want := range wants {
		if !strings.Contains(body, want) {
			t.Fatalf("body missing %q; got %q", want, body)
		}
	}

	if strings.Contains(body, "checked") {
		t.Fatalf("refused close should leave checkbox unchecked; got %q", body)
	}
}

// TestTicketClosedControl_NoError verifies no error span renders when Error is
// empty.
func TestTicketClosedControl_NoError(t *testing.T) {
	t.Parallel()

	h := newTestHandlers(t, time.Now)

	id := uuid.New()
	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/tickets/"+id.String(), http.NoBody)
	w := httptest.NewRecorder()

	h.render(w, r, "ticket_closed_control", pageData{Ticket: &tickets.Ticket{ID: id}})

	body := w.Body.String()
	if strings.Contains(body, `class="error"`) {
		t.Fatalf("expected no error span when Error is empty; got %q", body)
	}
}
