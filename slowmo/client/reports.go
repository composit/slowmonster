package client

import (
	"context"
	"fmt"

	"git.sr.ht/~mr_mattr/slowmonster/api"
)

// ReportClient is the interface to the reports API.
type ReportClient interface {
	TicketTotals(query *api.TotalsQuery) ([]*api.TotalReport, error)
}

// TicketTotals calls the report API and returns totals for the given query.
func (s *Session) TicketTotals(query *api.TotalsQuery) ([]*api.TotalReport, error) {
	c := api.NewReportServClient(s.Conn)

	resp, err := c.Totals(context.Background(), query)
	if err != nil {
		return nil, fmt.Errorf("calling totals API: %w", err)
	}

	return resp.GetReports(), nil
}
