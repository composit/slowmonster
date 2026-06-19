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

// TestTicketList_ChildCountBadge verifies the list path: a ticket with a
// positive count in ChildCounts shows a badge with the number and tooltip; a
// ticket absent from the map shows no badge.
func TestTicketList_ChildCountBadge(t *testing.T) {
	t.Parallel()

	h := newTestHandlers(t, time.Now)

	withKids := uuid.New()
	noKids := uuid.New()

	data := pageData{
		Tickets: []tickets.Ticket{
			{ID: withKids, Description: "Has children"},
			{ID: noKids, Description: "Lonely"},
		},
		ChildCounts: map[uuid.UUID]int{withKids: 2},
	}

	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", http.NoBody)
	w := httptest.NewRecorder()

	h.render(w, r, "ticket_list", data)
	body := w.Body.String()

	if !strings.Contains(body, `title="2 open children"`) {
		t.Fatalf("expected child-count tooltip for ticket with 2 children; got %q", body)
	}

	if got := strings.Count(body, "open children"); got != 1 {
		t.Fatalf("expected exactly one child-count badge, got %d; body=%q", got, body)
	}
}

// TestTicketListItem_ChildCountFromPageData verifies the single-fragment path
// (used by toggleComplete): ChildCount comes from the pageData field, not a map.
func TestTicketListItem_ChildCountFromPageData(t *testing.T) {
	t.Parallel()

	h := newTestHandlers(t, time.Now)
	id := uuid.New()

	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", http.NoBody)
	w := httptest.NewRecorder()

	h.render(w, r, "ticket_list_item", pageData{
		Ticket:     &tickets.Ticket{ID: id, Description: "X"},
		ChildCount: 3,
	})
	body := w.Body.String()

	if !strings.Contains(body, `title="3 open children"`) {
		t.Fatalf("expected badge tooltip for ChildCount=3; got %q", body)
	}

	if !strings.Contains(body, ">3</span>") {
		t.Fatalf("expected badge text 3; got %q", body)
	}
}

// TestTicketListItem_ZeroChildCountHidesBadge verifies the zero case: no badge.
func TestTicketListItem_ZeroChildCountHidesBadge(t *testing.T) {
	t.Parallel()

	h := newTestHandlers(t, time.Now)
	id := uuid.New()

	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", http.NoBody)
	w := httptest.NewRecorder()

	h.render(w, r, "ticket_list_item", pageData{
		Ticket:     &tickets.Ticket{ID: id, Description: "X"},
		ChildCount: 0,
	})
	body := w.Body.String()

	if strings.Contains(body, "open children") {
		t.Fatalf("expected no child-count badge for ChildCount=0; got %q", body)
	}
}
