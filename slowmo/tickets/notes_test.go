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

	preserved := []struct {
		got     any
		want    any
		name    string
		missing bool
	}{
		{name: "Order", missing: got.Order == nil, got: got.GetOrder(), want: order},
		{name: "CompletedAt", missing: got.CompletedAt == nil, got: got.GetCompletedAt(), want: completed},
		{name: "RecurrenceCount", missing: got.RecurrenceCount == nil, got: got.GetRecurrenceCount(), want: count},
		{name: "RecurrenceUnit", missing: got.RecurrenceUnit == nil, got: got.GetRecurrenceUnit(), want: unit},
		{name: "Priority", missing: got.Priority == nil, got: got.GetPriority(), want: int64(1)},
	}

	for _, f := range preserved {
		if f.missing || f.got != f.want {
			t.Errorf("%s was not preserved: missing=%v got=%v want=%v", f.name, f.missing, f.got, f.want)
		}
	}
}
