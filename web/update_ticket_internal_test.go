package web

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"git.sr.ht/~mr_mattr/slowmonster/internal/keys"
	"git.sr.ht/~mr_mattr/slowmonster/internal/tickets"
)

// applyFormToTicket is a helper that issues applyTicketFormValues against a
// ticket and returns the ticket (modified in place) plus any error.
func applyFormToTicket(t *testing.T, ticket *tickets.Ticket, formBody string) error {
	t.Helper()

	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/tickets/x",
		strings.NewReader(formBody))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	w := httptest.NewRecorder()

	return applyTicketFormValues(w, req, ticket, time.UTC)
}

// TestApplyTicketFormValues_EmptyPriorityClearsPriority verifies that
// submitting an empty priority field explicitly sets ticket.Priority = nil,
// allowing an edit to clear a previously-set priority.
//
// Before Change 2 the empty branch was skipped, so a loaded ticket with a
// non-nil Priority would silently preserve the old value rather than clear it.
func TestApplyTicketFormValues_EmptyPriorityClearsPriority(t *testing.T) {
	t.Parallel()

	pri := int64(5)
	ticket := &tickets.Ticket{Priority: &pri}

	err := applyFormToTicket(t, ticket, "description=foo&priority=")
	if err != nil {
		t.Fatalf("applyTicketFormValues error: %v", err)
	}

	if ticket.Priority != nil {
		t.Errorf("expected Priority to be nil after empty priority field, got %v", *ticket.Priority)
	}
}

// TestApplyTicketFormValues_NonEmptyPrioritySetsPriority verifies the normal
// case: a non-empty, parseable priority value sets the field.
func TestApplyTicketFormValues_NonEmptyPrioritySetsPriority(t *testing.T) {
	t.Parallel()

	ticket := &tickets.Ticket{}

	err := applyFormToTicket(t, ticket, "description=foo&priority=7")
	if err != nil {
		t.Fatalf("applyTicketFormValues error: %v", err)
	}

	if ticket.Priority == nil {
		t.Fatal("expected Priority to be set, got nil")
	}

	if *ticket.Priority != 7 {
		t.Errorf("expected Priority = 7, got %d", *ticket.Priority)
	}
}

// TestApplyTicketFormValues_CreateWithEmptyPriorityNil verifies that on
// create (ticket starts with nil Priority) an empty priority field leaves
// Priority nil — same net effect as before Change 2.
func TestApplyTicketFormValues_CreateWithEmptyPriorityNil(t *testing.T) {
	t.Parallel()

	ticket := &tickets.Ticket{}

	err := applyFormToTicket(t, ticket, "description=foo&priority=")
	if err != nil {
		t.Fatalf("applyTicketFormValues error: %v", err)
	}

	if ticket.Priority != nil {
		t.Errorf("expected Priority to remain nil, got %v", *ticket.Priority)
	}
}

// postUpdateTicketBadID drives updateTicket with an invalid path id.
// This exercises the early-return 404 path that requires no DB access.
func postUpdateTicketBadID(t *testing.T) *httptest.ResponseRecorder {
	t.Helper()

	h := newTestHandlers(t, time.Now)

	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/tickets/notauuid",
		strings.NewReader("description=test"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.SetPathValue("id", "not-a-uuid")
	req = req.WithContext(context.WithValue(req.Context(), keys.UserID{}, uuid.New()))
	req = req.WithContext(context.WithValue(req.Context(), keys.Timezone{}, time.UTC))

	rr := httptest.NewRecorder()
	h.updateTicket(rr, req)

	return rr
}

// TestUpdateTicket_InvalidIDReturns404 ensures a malformed ticket ID yields 404
// before any DB access.
func TestUpdateTicket_InvalidIDReturns404(t *testing.T) {
	t.Parallel()

	rr := postUpdateTicketBadID(t)

	if rr.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want %d", rr.Code, http.StatusNotFound)
	}
}
