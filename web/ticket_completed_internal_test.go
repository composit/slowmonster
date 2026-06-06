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

// TestCompletedControlRequest verifies the dual-context disambiguation: the
// /tickets/{id}/complete endpoint is hit from both the list-page checkbox
// (which targets #ticket-<id>) and the detail-page control (which targets
// #ticket-completed-<id>). Only the latter should render the detail fragment.
func TestCompletedControlRequest(t *testing.T) {
	t.Parallel()

	id := uuid.New()

	cases := []struct {
		name   string
		target string
		want   bool
	}{
		{name: "detail control", target: "ticket-completed-" + id.String(), want: true},
		{name: "list item", target: "ticket-" + id.String(), want: false},
		{name: "empty", target: "", want: false},
		{name: "unrelated", target: "running-banner", want: false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			r := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/tickets/"+id.String()+"/complete", http.NoBody)
			if tc.target != "" {
				r.Header.Set("Hx-Target", tc.target)
			}

			if got := completedControlRequest(r); got != tc.want {
				t.Fatalf("completedControlRequest(target=%q)=%v want %v", tc.target, got, tc.want)
			}
		})
	}
}

// TestTicketCompletedControl_RendersUnchecked ensures the detail-page completed
// control is a self-contained, self-targeting fragment posting to /complete.
func TestTicketCompletedControl_RendersUnchecked(t *testing.T) {
	t.Parallel()

	h := newTestHandlers(t, time.Now)

	id := uuid.New()
	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/tickets/"+id.String(), http.NoBody)
	w := httptest.NewRecorder()

	h.render(w, r, "ticket_completed_control", pageData{Ticket: &tickets.Ticket{ID: id}})

	body := w.Body.String()

	wants := []string{
		`id="ticket-completed-` + id.String() + `"`,
		`hx-post="/tickets/` + id.String() + `/complete"`,
		`hx-target="#ticket-completed-` + id.String() + `"`,
		`hx-swap="outerHTML"`,
		"Completed",
	}
	for _, want := range wants {
		if !strings.Contains(body, want) {
			t.Fatalf("body missing %q; got %q", want, body)
		}
	}

	if strings.Contains(body, "checked") {
		t.Fatalf("uncompleted ticket should not be checked; got %q", body)
	}
}

// TestTicketCompletedControl_RendersChecked ensures a completed ticket renders
// the checkbox as checked.
func TestTicketCompletedControl_RendersChecked(t *testing.T) {
	t.Parallel()

	h := newTestHandlers(t, time.Now)

	id := uuid.New()
	now := time.Now()
	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/tickets/"+id.String(), http.NoBody)
	w := httptest.NewRecorder()

	h.render(w, r, "ticket_completed_control", pageData{Ticket: &tickets.Ticket{ID: id, CompletedAt: &now}})

	body := w.Body.String()
	if !strings.Contains(body, "checked") {
		t.Fatalf("completed ticket should be checked; got %q", body)
	}
}
