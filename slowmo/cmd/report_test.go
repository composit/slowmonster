package cmd //nolint:testpackage // tests need access to unexported helpers

import (
	"errors"
	"strings"
	"testing"

	"git.sr.ht/~mr_mattr/slowmonster/api"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/client"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/testhelper"
)

type fakeReportAndTicketClient struct {
	tickets       []*api.Ticket
	createCall    *createCall
	listResponse  []*api.Report
	listErr       error
	deleted       string
	deleteErr     error
	createReturns *api.Report
	createErr     error
}

type createCall struct {
	name    string
	entries []*api.ReportEntry
}

func (f *fakeReportAndTicketClient) GetTickets() ([]*api.Ticket, error) {
	return f.tickets, nil
}

func (f *fakeReportAndTicketClient) CreateTicket(*api.Ticket) error                       { return nil }
func (f *fakeReportAndTicketClient) UpdateTicket(*api.Ticket) error                       { return nil }
func (f *fakeReportAndTicketClient) DeleteTicket(*api.Ticket) error                       { return nil }
func (f *fakeReportAndTicketClient) ReorderTickets([]client.TicketOrder, []string) error { return nil }

func (f *fakeReportAndTicketClient) CreateReport(name string, entries []*api.ReportEntry) (*api.Report, error) {
	f.createCall = &createCall{name: name, entries: entries}

	return f.createReturns, f.createErr
}

func (f *fakeReportAndTicketClient) ListReports() ([]*api.Report, error) {
	return f.listResponse, f.listErr
}

func (f *fakeReportAndTicketClient) DeleteReport(name string) error {
	f.deleted = name

	return f.deleteErr
}

func (f *fakeReportAndTicketClient) RunReports() ([]*api.ExecutedReport, error) {
	return nil, nil
}

func TestRunCreateReportHappyPath(t *testing.T) {
	t.Parallel()

	ticketID := "00000000-0000-0000-0000-000011111111"

	client := &fakeReportAndTicketClient{
		tickets: []*api.Ticket{
			{Id: ticketID, Description: "Test ticket"},
		},
		createReturns: &api.Report{Name: "weekly", Entries: []*api.ReportEntry{{}}},
	}

	u := testhelper.NewReturner()
	// Sequence: name, metric, style, period, goal, "n" (no more entries), "y" (confirm save)
	u.SetReadQueue("weekly", "t", "t", "m", "100", "n", "y")
	u.SetSelect(ticketID+" - Test ticket", nil)

	if err := runCreateReport(client, u, client); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if client.createCall == nil {
		t.Fatal("CreateReport not called")
	}

	if client.createCall.name != "weekly" {
		t.Errorf("name: got %q want %q", client.createCall.name, "weekly")
	}

	if len(client.createCall.entries) != 1 {
		t.Fatalf("entries: got %d want 1", len(client.createCall.entries))
	}

	got := client.createCall.entries[0]
	if got.GetTicketId() != ticketID {
		t.Errorf("ticket id: got %q want %q", got.GetTicketId(), ticketID)
	}

	if got.GetMetric() != "time" || got.GetStyle() != "total" || got.GetPeriod() != "month" {
		t.Errorf("entry fields wrong: %+v", got)
	}

	if got.GetGoal() != 100 {
		t.Errorf("goal: got %v want 100", got.GetGoal())
	}
}

func TestRunCreateReportRejectsBadName(t *testing.T) {
	t.Parallel()

	ticketID := "00000000-0000-0000-0000-000011111111"

	client := &fakeReportAndTicketClient{
		tickets:       []*api.Ticket{{Id: ticketID, Description: "Test"}},
		createReturns: &api.Report{Name: "ok"},
	}

	u := testhelper.NewReturner()
	// "Bad Name" rejected (uppercase + space), then "ok-name" accepted.
	u.SetReadQueue("Bad Name", "ok-name", "t", "t", "d", "1", "n", "y")
	u.SetSelect(ticketID+" - Test", nil)

	if err := runCreateReport(client, u, client); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if client.createCall == nil || client.createCall.name != "ok-name" {
		t.Errorf("expected name 'ok-name', got call %+v", client.createCall)
	}

	if !strings.Contains(u.Output(), "name must match") {
		t.Errorf("expected validation message; output:\n%s", u.Output())
	}
}

func TestRunCreateReportRejectsBadGoal(t *testing.T) {
	t.Parallel()

	ticketID := "00000000-0000-0000-0000-000011111111"

	client := &fakeReportAndTicketClient{
		tickets:       []*api.Ticket{{Id: ticketID, Description: "Test"}},
		createReturns: &api.Report{Name: "n"},
	}

	u := testhelper.NewReturner()
	// goal: "abc" rejected, "1.5" accepted.
	u.SetReadQueue("n", "t", "t", "d", "abc", "1.5", "n", "y")
	u.SetSelect(ticketID+" - Test", nil)

	if err := runCreateReport(client, u, client); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if client.createCall.entries[0].GetGoal() != 1.5 {
		t.Errorf("goal: got %v want 1.5", client.createCall.entries[0].GetGoal())
	}

	if !strings.Contains(u.Output(), "invalid number") {
		t.Errorf("expected validation message; output:\n%s", u.Output())
	}
}

func TestRunListReports(t *testing.T) {
	t.Parallel()

	client := &fakeReportAndTicketClient{
		listResponse: []*api.Report{
			{Name: "weekly", Entries: []*api.ReportEntry{{}, {}, {}}},
			{Name: "quarterly", Entries: []*api.ReportEntry{{}, {}}},
		},
	}

	u := testhelper.NewReturner()

	if err := runListReports(client, u); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	out := u.Output()
	if !strings.Contains(out, "weekly  (3 entries)") || !strings.Contains(out, "quarterly  (2 entries)") {
		t.Errorf("unexpected list output:\n%s", out)
	}
}

func TestRunDeleteReportConfirms(t *testing.T) {
	t.Parallel()

	client := &fakeReportAndTicketClient{}

	u := testhelper.NewReturner()
	u.SetReadQueue("y")

	if err := runDeleteReport(client, u, "weekly"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if client.deleted != "weekly" {
		t.Errorf("deleted: got %q want %q", client.deleted, "weekly")
	}
}

func TestRunDeleteReportCancels(t *testing.T) {
	t.Parallel()

	client := &fakeReportAndTicketClient{}

	u := testhelper.NewReturner()
	u.SetReadQueue("n")

	if err := runDeleteReport(client, u, "weekly"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if client.deleted != "" {
		t.Errorf("expected no delete, got %q", client.deleted)
	}
}

func TestRunDeleteReportPropagatesError(t *testing.T) {
	t.Parallel()

	wantErr := errors.New("boom")
	client := &fakeReportAndTicketClient{deleteErr: wantErr}

	u := testhelper.NewReturner()
	u.SetReadQueue("y")

	err := runDeleteReport(client, u, "weekly")
	if !errors.Is(err, wantErr) {
		t.Errorf("got %v, want errors.Is(%v)", err, wantErr)
	}
}
