package tickets_test

import (
	"testing"
	"time"

	"git.sr.ht/~mr_mattr/slowmonster/api"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/testhelper"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/tickets"
)

func TestEditNotesPreservesAllTicketFields(t *testing.T) {
	t.Parallel()

	completed := time.Date(2026, 7, 1, 12, 0, 0, 0, time.UTC).UnixNano()
	order := 3.5
	count := int64(2)
	unit := "week"

	src := &api.Ticket{
		Id:              "00000000-0000-0000-0000-0000aaaaaaaa",
		Description:     "Recurring chore",
		Notes:           "old notes",
		Priority:        int64Ptr(1),
		Order:           &order,
		CompletedAt:     &completed,
		RecurrenceCount: &count,
		RecurrenceUnit:  &unit,
	}

	c := &TestTicketClient{Tickets: []*api.Ticket{src}}
	u := testhelper.NewReturner()
	u.SetEdits([]byte("old notes"), []byte("new notes"))

	if err := tickets.EditNotes(t.Context(), c, u, src.GetId()); err != nil {
		t.Fatalf("EditNotes: %v", err)
	}

	if len(c.UpdatedTickets) != 1 {
		t.Fatalf("expected 1 update, got %d", len(c.UpdatedTickets))
	}

	got := c.UpdatedTickets[0]

	if got.GetNotes() != "new notes" {
		t.Errorf("Notes = %q, want %q", got.GetNotes(), "new notes")
	}

	if got.Order == nil || got.GetOrder() != order {
		t.Errorf("Order was not preserved: %v", got.Order)
	}

	if got.CompletedAt == nil || got.GetCompletedAt() != completed {
		t.Errorf("CompletedAt was not preserved: %v", got.CompletedAt)
	}

	if got.RecurrenceCount == nil || got.GetRecurrenceCount() != count {
		t.Errorf("RecurrenceCount was not preserved: %v", got.RecurrenceCount)
	}

	if got.RecurrenceUnit == nil || got.GetRecurrenceUnit() != unit {
		t.Errorf("RecurrenceUnit was not preserved: %v", got.RecurrenceUnit)
	}

	if got.Priority == nil || got.GetPriority() != 1 {
		t.Errorf("Priority was not preserved: %v", got.Priority)
	}
}
