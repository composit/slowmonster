package api //nolint:testpackage // tests need access to unexported conversion functions

import (
	"testing"

	"github.com/google/uuid"

	"git.sr.ht/~mr_mattr/slowmonster/internal/reports"
)

func TestProtoEntryToInternal(t *testing.T) {
	t.Parallel()

	ticketID := uuid.MustParse("00000000-0000-0000-0000-000000000001")

	in := &ReportEntry{
		TicketId: ticketID.String(),
		Metric:   "time",
		Style:    "total",
		Period:   "month",
		Goal:     100.5,
	}

	got, err := protoEntryToInternal(in)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	want := reports.Entry{
		TicketID: ticketID,
		Metric:   "time",
		Style:    "total",
		Period:   "month",
		Goal:     100.5,
	}

	if got.TicketID != want.TicketID || got.Metric != want.Metric || got.Style != want.Style ||
		got.Period != want.Period || got.Goal != want.Goal {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestProtoEntryToInternalRejectsBadUUID(t *testing.T) {
	t.Parallel()

	_, err := protoEntryToInternal(&ReportEntry{TicketId: "not-a-uuid"})
	if err == nil {
		t.Fatal("expected error for bad UUID")
	}
}

func TestProtoEntryToInternalRejectsBadMetric(t *testing.T) {
	t.Parallel()

	_, err := protoEntryToInternal(&ReportEntry{
		TicketId: "00000000-0000-0000-0000-000000000001",
		Metric:   "hours",
		Style:    "total",
		Period:   "month",
	})
	if err == nil {
		t.Fatal("expected error for bad metric")
	}
}

func TestExecutedToProto(t *testing.T) {
	t.Parallel()

	ticketID := uuid.MustParse("00000000-0000-0000-0000-000000000002")

	in := &reports.Executed{
		Name: "weekly",
		Entries: []reports.ExecutedEntry{
			{
				TicketID:          ticketID,
				TicketDescription: "Tckt-1",
				Metric:            "amount",
				Style:             "average",
				Period:            "week",
				Goal:              20,
				Value:             12.5,
			},
		},
	}

	got := executedToProto(in)

	if got.GetName() != "weekly" {
		t.Errorf("name: got %q want %q", got.GetName(), "weekly")
	}

	if len(got.GetEntries()) != 1 {
		t.Fatalf("entries: got %d want 1", len(got.GetEntries()))
	}

	e := got.GetEntries()[0]
	if e.GetTicketId() != ticketID.String() {
		t.Errorf("ticket id: got %q want %q", e.GetTicketId(), ticketID.String())
	}

	if e.GetTicketDescription() != "Tckt-1" {
		t.Errorf("description mismatch")
	}

	if e.GetValue() != 12.5 {
		t.Errorf("value: got %v want 12.5", e.GetValue())
	}
}
