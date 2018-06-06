package reports

import (
	"time"

	"github.com/composit/slowmo/api"
	"github.com/composit/slowmo/cli/pkg/client"
	"github.com/composit/slowmo/cli/pkg/display"
	"github.com/composit/slowmo/cli/pkg/ui"
	"github.com/pkg/errors"
)

//TicketReport represents represents ticket data given some parameters
type TicketReport struct {
	TicketID    int64   `json:"id"`
	Description string  `json:"description"`
	Total       float64 `json:"total"`
	Totals      []Total `json:"totals"`
}

//Total is the total time/amount between two times
type Total struct {
	StartTime time.Time `json:"start_time"`
	EndTime   time.Time `json:"end_time"`
	Total     float64   `json:"total"`
}

//TicketTotals retrieves and displays the report information
func TicketTotals(c client.ReportClient, tIDs []int64, start time.Time, end time.Time, reportType string) error {
	q := api.TotalsQuery{
		TicketIds: tIDs,
		Start:     start.UnixNano(),
		End:       end.UnixNano(),
	}

	rs, err := c.TicketTotals(q)
	if err != nil {
		return errors.Wrap(err, "error getting report from the API")
	}

	var reports []TicketReport
	for _, r := range rs {
		reports = append(reports, aToTicketReport(r))
	}

	ui := ui.UI
	for _, t := range reports {
		ui.Displayf("%d - %s\n", t.TicketID, t.Description)

		if t.Total != 0.0 {
			ui.Displayf("Total: %f\n", t.Total)
		}

		for _, total := range t.Totals {
			ui.Displayf("%s - %s: %f\n", display.TimeStr(&total.StartTime, ui.Location()), display.TimeStr(&total.EndTime, ui.Location()), total.Total)
		}

		ui.Displayln("#################")
	}

	return nil
}

func aToTicketReport(a api.TotalReport) TicketReport {
	r := TicketReport{
		TicketID:    a.TicketId,
		Description: a.Description,
		Total:       a.Total,
	}

	for _, t := range a.Totals {
		r.Totals = append(r.Totals, Total{
			StartTime: time.Unix(0, t.StartTime),
			EndTime:   time.Unix(0, t.EndTime),
			Total:     t.Total,
		})
	}

	return r
}
