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
		TicketId:    ticketID.String(),
		Metric:      "time",
		Style:       "total",
		PeriodWeeks: 4,
		Goal:        100.5,
	}

	got, err := protoEntryToInternal(in)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	want := reports.Entry{
		TicketID:    ticketID,
		Metric:      "time",
		Style:       "total",
		PeriodWeeks: 4,
		Goal:        100.5,
	}

	if got.TicketID != want.TicketID || got.Metric != want.Metric || got.Style != want.Style ||
		got.PeriodWeeks != want.PeriodWeeks || got.Goal != want.Goal {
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

func TestProtoEntryToInternalRejectsInvalidEnums(t *testing.T) {
	t.Parallel()

	const validTicketID = "00000000-0000-0000-0000-000000000001"

	cases := []struct {
		entry *ReportEntry
		name  string
	}{
		{
			name:  "bad metric",
			entry: &ReportEntry{TicketId: validTicketID, Metric: "hours", Style: "total", PeriodWeeks: 4},
		},
		{
			name:  "bad style",
			entry: &ReportEntry{TicketId: validTicketID, Metric: "time", Style: "median", PeriodWeeks: 4},
		},
		{
			name:  "bad period",
			entry: &ReportEntry{TicketId: validTicketID, Metric: "time", Style: "total", PeriodWeeks: 0},
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()

			if _, err := protoEntryToInternal(c.entry); err == nil {
				t.Fatalf("expected error for %s", c.name)
			}
		})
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
				PeriodWeeks:       1,
				Goal:              20,
				Value:             12.5,
				Today:             3,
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

	if e.GetToday() != 3 {
		t.Errorf("today: got %v want 3", e.GetToday())
	}
}

func TestReportToProto(t *testing.T) {
	t.Parallel()

	reportID := uuid.MustParse("00000000-0000-0000-0000-0000000000aa")
	entryID := uuid.MustParse("00000000-0000-0000-0000-0000000000bb")
	ticketID := uuid.MustParse("00000000-0000-0000-0000-0000000000cc")

	in := &reports.Report{
		ID:   reportID,
		Name: "weekly",
		Entries: []reports.Entry{
			{
				ID:          entryID,
				TicketID:    ticketID,
				Metric:      "time",
				Style:       "total",
				PeriodWeeks: 1,
				Goal:        5,
			},
		},
	}

	got := reportToProto(in)

	if got.GetId() != reportID.String() {
		t.Errorf("id: got %q want %q", got.GetId(), reportID.String())
	}

	if got.GetName() != "weekly" {
		t.Errorf("name: got %q want %q", got.GetName(), "weekly")
	}

	if len(got.GetEntries()) != 1 {
		t.Fatalf("entries: got %d want 1", len(got.GetEntries()))
	}

	e := got.GetEntries()[0]
	if e.GetId() != entryID.String() {
		t.Errorf("entry id: got %q want %q", e.GetId(), entryID.String())
	}

	if e.GetTicketId() != ticketID.String() {
		t.Errorf("entry ticket id: got %q want %q", e.GetTicketId(), ticketID.String())
	}

	if e.GetMetric() != "time" || e.GetStyle() != "total" || e.GetPeriodWeeks() != 1 {
		t.Errorf("entry fields wrong: %+v", e)
	}

	if e.GetGoal() != 5 {
		t.Errorf("goal: got %v want 5", e.GetGoal())
	}
}

func TestReportToProtoNoEntries(t *testing.T) {
	t.Parallel()

	in := &reports.Report{
		ID:   uuid.MustParse("00000000-0000-0000-0000-0000000000dd"),
		Name: "empty",
	}

	got := reportToProto(in)

	if got.GetEntries() == nil {
		t.Fatal("entries: got nil, want empty slice")
	}

	if len(got.GetEntries()) != 0 {
		t.Errorf("entries: got %d want 0", len(got.GetEntries()))
	}
}
