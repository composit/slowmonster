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

// TestTicketNotes_RendersCollapseStructure verifies the notes block renders
// the notes text plus the (initially hidden) expand/collapse toggle button
// that notes.js unhides when the content overflows the 5-line clamp.
func TestTicketNotes_RendersCollapseStructure(t *testing.T) {
	t.Parallel()

	h := newTestHandlers(t, time.Now)

	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", http.NoBody)
	w := httptest.NewRecorder()

	h.render(w, r, "ticket_notes", pageData{
		Ticket: &tickets.Ticket{ID: uuid.New(), Description: "X", Notes: "line one\nline two"},
	})
	body := w.Body.String()

	if !strings.Contains(body, `class="ticket-notes"`) {
		t.Fatalf("expected ticket-notes container; got %q", body)
	}

	if !strings.Contains(body, "line one\nline two") {
		t.Fatalf("expected notes text in output; got %q", body)
	}

	if !strings.Contains(body, `class="notes-toggle" hidden`) {
		t.Fatalf("expected hidden notes-toggle button; got %q", body)
	}
}

// TestTicketNotes_EmptyNotesRendersNothing verifies a ticket without notes
// produces no notes block at all.
func TestTicketNotes_EmptyNotesRendersNothing(t *testing.T) {
	t.Parallel()

	h := newTestHandlers(t, time.Now)

	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", http.NoBody)
	w := httptest.NewRecorder()

	h.render(w, r, "ticket_notes", pageData{
		Ticket: &tickets.Ticket{ID: uuid.New(), Description: "X"},
	})
	body := w.Body.String()

	if strings.Contains(body, "ticket-notes") {
		t.Fatalf("expected no notes block for empty notes; got %q", body)
	}
}
