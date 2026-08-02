package invoice_test

import (
	"testing"

	"github.com/google/uuid"

	"git.sr.ht/~mr_mattr/slowmonster/internal/invoice"
	"git.sr.ht/~mr_mattr/slowmonster/internal/tickets"
)

func TestBuildLinesDropsAllZeroRows(t *testing.T) {
	t.Parallel()

	id1 := uuid.MustParse("00000000-0000-0000-0000-000000000001")
	id2 := uuid.MustParse("00000000-0000-0000-0000-000000000002")

	in := []tickets.TicketTotals{
		{TicketID: id1, Description: "alpha", TimeTotal: 0, AmountTotal: 0},
		{TicketID: id2, Description: "beta", TimeTotal: 1.5, AmountTotal: 0},
	}

	got := invoice.BuildLines(in)

	if len(got) != 1 {
		t.Fatalf("len: got %d want 1", len(got))
	}

	if got[0].TicketID != id2 {
		t.Errorf("ticket id: got %v want %v", got[0].TicketID, id2)
	}
}

func TestBuildLinesKeepsAmountOnlyAndTimeOnlyRows(t *testing.T) {
	t.Parallel()

	id1 := uuid.MustParse("00000000-0000-0000-0000-000000000001")
	id2 := uuid.MustParse("00000000-0000-0000-0000-000000000002")

	in := []tickets.TicketTotals{
		{TicketID: id1, Description: "time-only", TimeTotal: 2.0, AmountTotal: 0},
		{TicketID: id2, Description: "amount-only", TimeTotal: 0, AmountTotal: 50.0},
	}

	got := invoice.BuildLines(in)

	if len(got) != 2 {
		t.Fatalf("len: got %d want 2", len(got))
	}
}

func TestBuildLinesSortsByDescriptionCaseInsensitive(t *testing.T) {
	t.Parallel()

	id1 := uuid.MustParse("00000000-0000-0000-0000-000000000001")
	id2 := uuid.MustParse("00000000-0000-0000-0000-000000000002")
	id3 := uuid.MustParse("00000000-0000-0000-0000-000000000003")

	in := []tickets.TicketTotals{
		{TicketID: id1, Description: "Charlie", TimeTotal: 1, AmountTotal: 0},
		{TicketID: id2, Description: "alpha", TimeTotal: 1, AmountTotal: 0},
		{TicketID: id3, Description: "bravo", TimeTotal: 1, AmountTotal: 0},
	}

	got := invoice.BuildLines(in)

	wantOrder := []string{"alpha", "bravo", "Charlie"}
	for i, ln := range got {
		if ln.Description != wantOrder[i] {
			t.Errorf("position %d: got %q want %q", i, ln.Description, wantOrder[i])
		}
	}
}

func TestBuildLinesCopiesTotals(t *testing.T) {
	t.Parallel()

	id := uuid.MustParse("00000000-0000-0000-0000-000000000001")

	in := []tickets.TicketTotals{
		{TicketID: id, Description: "x", TimeTotal: 12600, AmountTotal: 200.0},
	}

	got := invoice.BuildLines(in)

	if len(got) != 1 {
		t.Fatalf("len: got %d want 1", len(got))
	}

	if got[0].TimeHours != 3.5 || got[0].AmountTotal != 200.0 {
		t.Errorf("totals: got time=%v amount=%v want 3.5/200.0", got[0].TimeHours, got[0].AmountTotal)
	}
}

func TestBuildLinesEmptyInputReturnsEmpty(t *testing.T) {
	t.Parallel()

	got := invoice.BuildLines(nil)
	if got == nil {
		t.Fatal("got nil, want non-nil empty slice")
	}

	if len(got) != 0 {
		t.Errorf("len: got %d want 0", len(got))
	}
}

func TestBuildLinesPreservesInputOrderOnDescriptionTies(t *testing.T) {
	t.Parallel()

	id1 := uuid.MustParse("00000000-0000-0000-0000-000000000001")
	id2 := uuid.MustParse("00000000-0000-0000-0000-000000000002")
	id3 := uuid.MustParse("00000000-0000-0000-0000-000000000003")

	in := []tickets.TicketTotals{
		{TicketID: id1, Description: "Design", TimeTotal: 1, AmountTotal: 0},
		{TicketID: id2, Description: "design", TimeTotal: 2, AmountTotal: 0},
		{TicketID: id3, Description: "design", TimeTotal: 3, AmountTotal: 0},
	}

	got := invoice.BuildLines(in)

	wantIDs := []uuid.UUID{id1, id2, id3}
	for i, ln := range got {
		if ln.TicketID != wantIDs[i] {
			t.Errorf("position %d: got %v want %v", i, ln.TicketID, wantIDs[i])
		}
	}
}
