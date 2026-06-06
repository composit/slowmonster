package api //nolint:testpackage // tests need access to unexported conversion functions

import (
	"testing"
	"time"

	"github.com/google/uuid"

	"git.sr.ht/~mr_mattr/slowmonster/internal/invoice"
)

func TestInvoiceToProtoCopiesAllFields(t *testing.T) {
	t.Parallel()

	parentID := uuid.MustParse("00000000-0000-0000-0000-000000000001")
	childID := uuid.MustParse("00000000-0000-0000-0000-000000000002")

	loc := time.UTC
	start := time.Date(2025, time.March, 1, 0, 0, 0, 0, loc)
	end := time.Date(2025, time.April, 1, 0, 0, 0, 0, loc)

	in := invoice.Invoice{
		TicketID:          parentID,
		TicketDescription: "client X",
		PeriodStart:       start,
		PeriodEnd:         end,
		Lines: []invoice.Line{
			{TicketID: childID, Description: "design", TimeHours: 4.5, AmountTotal: 200.0},
		},
	}

	got := invoiceToProto(&in)

	if got.GetTicketId() != parentID.String() {
		t.Errorf("ticket id: got %q want %q", got.GetTicketId(), parentID.String())
	}

	if got.GetTicketDescription() != "client X" {
		t.Errorf("description: got %q want %q", got.GetTicketDescription(), "client X")
	}

	if got.GetPeriodStart() != start.UnixNano() {
		t.Errorf("period start: got %d want %d", got.GetPeriodStart(), start.UnixNano())
	}

	if got.GetPeriodEnd() != end.UnixNano() {
		t.Errorf("period end: got %d want %d", got.GetPeriodEnd(), end.UnixNano())
	}

	if len(got.GetLines()) != 1 {
		t.Fatalf("lines: got %d want 1", len(got.GetLines()))
	}

	ln := got.GetLines()[0]
	if ln.GetTicketId() != childID.String() {
		t.Errorf("line ticket id: got %q want %q", ln.GetTicketId(), childID.String())
	}

	if ln.GetTimeHours() != 4.5 {
		t.Errorf("line hours: got %v want 4.5", ln.GetTimeHours())
	}

	if ln.GetAmountTotal() != 200.0 {
		t.Errorf("line amount: got %v want 200.0", ln.GetAmountTotal())
	}
}

func TestInvoiceToProtoEmptyLinesYieldsEmptySlice(t *testing.T) {
	t.Parallel()

	in := invoice.Invoice{
		TicketID:          uuid.MustParse("00000000-0000-0000-0000-000000000001"),
		TicketDescription: "x",
	}

	got := invoiceToProto(&in)
	if got.GetLines() == nil {
		t.Fatal("lines: got nil, want empty non-nil slice")
	}

	if len(got.GetLines()) != 0 {
		t.Errorf("lines: got %d want 0", len(got.GetLines()))
	}
}
