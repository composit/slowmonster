package reports_test

import (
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

// TestReportClient is a test double for client.ReportClient.
type TestReportClient struct {
	Error   error
	Reports []*api.TotalReport
}

// TicketTotals implements client.ReportClient.
func (c *TestReportClient) TicketTotals(_ *api.TotalsQuery) ([]*api.TotalReport, error) {
	return c.Reports, c.Error
}
