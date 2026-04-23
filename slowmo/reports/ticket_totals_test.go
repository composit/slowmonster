package reports_test

import (
	"strings"
	"testing"
	"time"

	"git.sr.ht/~mr_mattr/slowmonster/api"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/reports"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/testhelper"
)

func TestReport(t *testing.T) {
	t.Parallel()

	c := &TestReportClient{
		Reports: []*api.TotalReport{},
		Error:   nil,
	}

	u := testhelper.NewReturner()

	if err := reports.TicketTotals(c, u, []string{"1", "2"}, time.Now().UTC(), time.Now().UTC(), "total"); err != nil {
		t.Error(err)
	}
}

func TestReportAverage(t *testing.T) {
	t.Parallel()

	anchor := time.Date(2026, 4, 22, 12, 0, 0, 0, time.UTC)

	// Time totals: 1d=1.5h, 7d=15.75h, 30d=52.5h. Expected averages:
	// 1d avg = 1.5/1   = 1.5h  → "1:30"
	// 7d avg = 15.75/7 = 2.25h → "2:15"
	// 30d avg = 52.5/30 = 1.75h → "1:45"
	timeRows := []*api.Total{
		{StartTime: anchor.Add(-24 * time.Hour).UnixNano(), EndTime: anchor.UnixNano(), Total: 1.5},
		{StartTime: anchor.Add(-7 * 24 * time.Hour).UnixNano(), EndTime: anchor.UnixNano(), Total: 15.75},
		{StartTime: anchor.Add(-30 * 24 * time.Hour).UnixNano(), EndTime: anchor.UnixNano(), Total: 52.5},
	}

	amountRows := []*api.Total{
		{StartTime: anchor.Add(-24 * time.Hour).UnixNano(), EndTime: anchor.UnixNano(), Total: 12.5},
		{StartTime: anchor.Add(-7 * 24 * time.Hour).UnixNano(), EndTime: anchor.UnixNano(), Total: 87.5},
		{StartTime: anchor.Add(-30 * 24 * time.Hour).UnixNano(), EndTime: anchor.UnixNano(), Total: 375.0},
	}

	c := &TestReportClient{
		Reports: []*api.TotalReport{
			{
				TicketId:     "ticket-1",
				Description:  "Test ticket",
				TimeTotals:   timeRows,
				AmountTotals: amountRows,
			},
		},
	}

	u := testhelper.NewReturner()

	if err := reports.TicketTotals(c, u, []string{"ticket-1"}, time.Time{}, anchor, "average"); err != nil {
		t.Fatalf("TicketTotals returned error: %v", err)
	}

	out := u.Output()

	wantSubstrings := []string{
		"ticket-1 - Test ticket",
		"Time:",
		"last 1d: 1:30 (avg 1:30/day)",
		"last 7d: 15:45 (avg 2:15/day)",
		"last 30d: 52:30 (avg 1:45/day)",
		"Amount:",
		"last 1d: 12.50 (avg 12.50/day)",
		"last 7d: 87.50 (avg 12.50/day)",
		"last 30d: 375.00 (avg 12.50/day)",
	}

	for _, want := range wantSubstrings {
		if !strings.Contains(out, want) {
			t.Errorf("output missing %q\nfull output:\n%s", want, out)
		}
	}
}

// TestReportClient is a test double for client.ReportClient.
type TestReportClient struct {
	Error   error
	Reports []*api.TotalReport
}

// TicketTotals implements client.ReportClient.
func (c *TestReportClient) TicketTotals(_ *api.TotalsQuery) ([]*api.TotalReport, error) {
	return c.Reports, c.Error
}
