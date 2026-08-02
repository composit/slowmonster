package cmd //nolint:testpackage // tests need access to unexported helpers

import (
	"context"
	"errors"
	"strings"
	"testing"

	"git.sr.ht/~mr_mattr/slowmonster/api"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/client"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/testhelper"
)

const testTicketID = "00000000-0000-0000-0000-000011111111"

var errTestBoom = errors.New("boom")

type fakeReportAndTicketClient struct {
	listErr       error
	deleteErr     error
	createErr     error
	createCall    *createCall
	createReturns *api.Report
	deleted       string
	tickets       []*api.Ticket
	listResponse  []*api.Report
}

type createCall struct {
	name    string
	entries []*api.ReportEntry
}

func (f *fakeReportAndTicketClient) GetTickets(_ context.Context) ([]*api.Ticket, error) {
	return f.tickets, nil
}

func (f *fakeReportAndTicketClient) CreateTicket(_ context.Context, t *api.Ticket) (*api.Ticket, error) {
	return t, nil
}

func (f *fakeReportAndTicketClient) UpdateTicket(_ context.Context, t *api.Ticket) (*api.Ticket, error) {
	return t, nil
}

func (f *fakeReportAndTicketClient) DeleteTicket(context.Context, *api.Ticket) error { return nil }

func (f *fakeReportAndTicketClient) ReorderTickets(context.Context, []client.TicketOrder, []string) error {
	return nil
}

func (f *fakeReportAndTicketClient) CreateReport(_ context.Context, name string, entries []*api.ReportEntry) (*api.Report, error) {
	f.createCall = &createCall{name: name, entries: entries}

	return f.createReturns, f.createErr
}

func (f *fakeReportAndTicketClient) ListReports(_ context.Context) ([]*api.Report, error) {
	return f.listResponse, f.listErr
}

func (f *fakeReportAndTicketClient) DeleteReport(_ context.Context, name string) error {
	f.deleted = name

	return f.deleteErr
}

func (f *fakeReportAndTicketClient) RunReports(_ context.Context) ([]*api.ExecutedReport, error) {
	return nil, nil
}

func TestRunCreateReportHappyPath(t *testing.T) {
	t.Parallel()

	ticketID := testTicketID

	fake := &fakeReportAndTicketClient{
		tickets: []*api.Ticket{
			{Id: ticketID, Description: "Test ticket"},
		},
		createReturns: &api.Report{Name: "weekly", Entries: []*api.ReportEntry{{}}},
	}

	u := testhelper.NewReturner()
	// Sequence: name, metric, style, weeks, goal, "n" (no more entries), "y" (confirm save)
	u.SetReadQueue("weekly", "t", "t", "4", "1:30", "n", "y")
	u.SetSelect(ticketID+" - Test ticket", nil)

	if err := runCreateReport(t.Context(), fake, u, fake); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if fake.createCall == nil {
		t.Fatal("CreateReport not called")
	}

	if fake.createCall.name != "weekly" {
		t.Errorf("name: got %q want %q", fake.createCall.name, "weekly")
	}

	if len(fake.createCall.entries) != 1 {
		t.Fatalf("entries: got %d want 1", len(fake.createCall.entries))
	}

	got := fake.createCall.entries[0]
	if got.GetTicketId() != ticketID {
		t.Errorf("ticket id: got %q want %q", got.GetTicketId(), ticketID)
	}

	if got.GetMetric() != "time" || got.GetStyle() != "total" || got.GetPeriodWeeks() != 4 {
		t.Errorf("entry fields wrong: %+v", got)
	}

	if got.GetGoal() != 5400 {
		t.Errorf("goal: got %v want 5400 (1:30 in seconds)", got.GetGoal())
	}
}

func TestRunCreateReportTimeGoalRetriesBadInput(t *testing.T) {
	t.Parallel()

	ticketID := testTicketID

	fake := &fakeReportAndTicketClient{
		tickets:       []*api.Ticket{{Id: ticketID, Description: "Test ticket"}},
		createReturns: &api.Report{Name: "weekly", Entries: []*api.ReportEntry{{}}},
	}

	u := testhelper.NewReturner()
	// Goal "nope" is rejected, then "90m" is accepted.
	u.SetReadQueue("weekly", "t", "t", "4", "nope", "90m", "n", "y")
	u.SetSelect(ticketID+" - Test ticket", nil)

	if err := runCreateReport(t.Context(), fake, u, fake); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if fake.createCall == nil || len(fake.createCall.entries) != 1 {
		t.Fatalf("expected one created entry, got %+v", fake.createCall)
	}

	if got := fake.createCall.entries[0].GetGoal(); got != 5400 {
		t.Errorf("goal: got %v want 5400 (90m in seconds)", got)
	}
}

func TestRunCreateReportAmountGoalStaysNumeric(t *testing.T) {
	t.Parallel()

	ticketID := testTicketID

	fake := &fakeReportAndTicketClient{
		tickets:       []*api.Ticket{{Id: ticketID, Description: "Test ticket"}},
		createReturns: &api.Report{Name: "weekly", Entries: []*api.ReportEntry{{}}},
	}

	u := testhelper.NewReturner()
	// Metric [a]mount: goal is a plain float, "90m" would be invalid here.
	u.SetReadQueue("weekly", "a", "t", "4", "12.5", "n", "y")
	u.SetSelect(ticketID+" - Test ticket", nil)

	if err := runCreateReport(t.Context(), fake, u, fake); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if fake.createCall == nil || len(fake.createCall.entries) != 1 {
		t.Fatalf("expected one created entry, got %+v", fake.createCall)
	}

	if got := fake.createCall.entries[0].GetGoal(); got != 12.5 {
		t.Errorf("goal: got %v want 12.5", got)
	}
}

func TestRunCreateReportRejectsBadName(t *testing.T) {
	t.Parallel()

	ticketID := testTicketID

	fake := &fakeReportAndTicketClient{
		tickets:       []*api.Ticket{{Id: ticketID, Description: "Test"}},
		createReturns: &api.Report{Name: "ok"},
	}

	u := testhelper.NewReturner()
	// "Bad Name" rejected (uppercase + space), then "ok-name" accepted.
	u.SetReadQueue("Bad Name", "ok-name", "t", "t", "1", "1", "n", "y")
	u.SetSelect(ticketID+" - Test", nil)

	if err := runCreateReport(t.Context(), fake, u, fake); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if fake.createCall == nil || fake.createCall.name != "ok-name" {
		t.Errorf("expected name 'ok-name', got call %+v", fake.createCall)
	}

	if !strings.Contains(u.Output(), "name must match") {
		t.Errorf("expected validation message; output:\n%s", u.Output())
	}
}

func TestRunCreateReportRejectsBadGoal(t *testing.T) {
	t.Parallel()

	ticketID := testTicketID

	fake := &fakeReportAndTicketClient{
		tickets:       []*api.Ticket{{Id: ticketID, Description: "Test"}},
		createReturns: &api.Report{Name: "n"},
	}

	u := testhelper.NewReturner()
	// goal: "abc" rejected, "1.5" accepted as 1.5 hours = 5400 seconds.
	u.SetReadQueue("n", "t", "t", "1", "abc", "1.5", "n", "y")
	u.SetSelect(ticketID+" - Test", nil)

	if err := runCreateReport(t.Context(), fake, u, fake); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if fake.createCall.entries[0].GetGoal() != 5400 {
		t.Errorf("goal: got %v want 5400 (1.5 hours in seconds)", fake.createCall.entries[0].GetGoal())
	}

	if !strings.Contains(u.Output(), "invalid goal") {
		t.Errorf("expected validation message; output:\n%s", u.Output())
	}
}

func TestRunListReports(t *testing.T) {
	t.Parallel()

	fake := &fakeReportAndTicketClient{
		listResponse: []*api.Report{
			{Name: "weekly", Entries: []*api.ReportEntry{{}, {}, {}}},
			{Name: "quarterly", Entries: []*api.ReportEntry{{}, {}}},
		},
	}

	u := testhelper.NewReturner()

	if err := runListReports(t.Context(), fake, u); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	out := u.Output()
	if !strings.Contains(out, "weekly  (3 entries)") || !strings.Contains(out, "quarterly  (2 entries)") {
		t.Errorf("unexpected list output:\n%s", out)
	}
}

func TestRunDeleteReportConfirms(t *testing.T) {
	t.Parallel()

	fake := &fakeReportAndTicketClient{}

	u := testhelper.NewReturner()
	u.SetReadQueue("y")

	if err := runDeleteReport(t.Context(), fake, u, "weekly"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if fake.deleted != "weekly" {
		t.Errorf("deleted: got %q want %q", fake.deleted, "weekly")
	}
}

func TestRunDeleteReportCancels(t *testing.T) {
	t.Parallel()

	fake := &fakeReportAndTicketClient{}

	u := testhelper.NewReturner()
	u.SetReadQueue("n")

	if err := runDeleteReport(t.Context(), fake, u, "weekly"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if fake.deleted != "" {
		t.Errorf("expected no delete, got %q", fake.deleted)
	}
}

func TestRunDeleteReportPropagatesError(t *testing.T) {
	t.Parallel()

	wantErr := errTestBoom
	fake := &fakeReportAndTicketClient{deleteErr: wantErr}

	u := testhelper.NewReturner()
	u.SetReadQueue("y")

	err := runDeleteReport(t.Context(), fake, u, "weekly")
	if !errors.Is(err, wantErr) {
		t.Errorf("got %v, want errors.Is(%v)", err, wantErr)
	}
}
