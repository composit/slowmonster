package reports_test

import (
	"testing"
	"time"

	"github.com/composit/slowmo/api"
	"github.com/composit/slowmo/cli/pkg/reports"
	"github.com/composit/slowmo/cli/testhelper"
)

func TestReport(t *testing.T) {
	c := &TestReportClient{
		Reports: []api.TotalReport{},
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
