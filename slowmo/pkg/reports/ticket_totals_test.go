package reports_test

import (
	"testing"
	"time"

	"git.sr.ht/~mr_mattr/slowmonster/api"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/pkg/reports"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/testhelper"
)

func TestReport(t *testing.T) {
	t.Parallel()

	c := &TestReportClient{
		Reports: []api.TotalReport{},
		Error:   nil,
	}

	u := testhelper.NewReturner()

	if err := reports.TicketTotals(c, u, []int64{1, 2}, time.Now().UTC(), time.Now().UTC(), "total"); err != nil {
		t.Error(err)
	}
}

type TestReportClient struct {
	Reports []api.TotalReport
	Error   error
}

func (c *TestReportClient) TicketTotals(q api.TotalsQuery) ([]api.TotalReport, error) {
	return c.Reports, c.Error
}
