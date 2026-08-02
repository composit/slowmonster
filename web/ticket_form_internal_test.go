package web

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"git.sr.ht/~mr_mattr/slowmonster/internal/tickets"
)

// TestTicketFormHasDateClearButtons ensures the edit form renders a Clear
// button for the datetime-local input. datetime-local inputs are hard to
// empty natively (especially on mobile pickers); without this button users
// cannot reliably clear a start time once set.
func TestTicketFormHasDateClearButtons(t *testing.T) {
	t.Parallel()

	h := newTestHandlers(t, time.Now)

	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", http.NoBody)
	w := httptest.NewRecorder()

	now := time.Now()
	h.render(w, r, "ticket_form.html", pageData{
		Title:  "Edit Ticket",
		Ticket: &tickets.Ticket{Description: "has dates", StartTime: &now},
	})

	body := w.Body.String()

	for _, id := range []string{"start_time"} {
		want := `document.getElementById('` + id + `').value=''`
		if !strings.Contains(body, want) {
			t.Errorf("ticket form must render a Clear button that empties #%s; want substring %q in body", id, want)
		}
	}
}
