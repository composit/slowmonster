// Package reports provides report generation for the slowmo CLI.
package reports

import (
	"fmt"
	"time"

	"git.sr.ht/~mr_mattr/slowmonster/api"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/client"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/display"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/ui"
)

// TicketReport represents ticket data given some parameters.
type TicketReport struct {
	Description  string  `json:"description"`
	TimeTotals   []Total `json:"time_totals"`
	AmountTotals []Total `json:"amount_totals"`
	TicketID     string  `json:"id"`
	TimeTotal    float64 `json:"time_total"`
	AmountTotal  float64 `json:"amount_total"`
}

// Total is the total time/amount between two times.
type Total struct {
	StartTime time.Time `json:"start_time"`
	EndTime   time.Time `json:"end_time"`
	Total     float64   `json:"total"`
}

// TicketTotals retrieves and displays the report information.
func TicketTotals(
	c client.ReportClient,
	u ui.Interactor,
	tIDs []string,
	start time.Time,
	end time.Time,
	reportType string,
) error {
	q := api.TotalsQuery{
		TicketIds:  tIDs,
		Start:      start.UnixNano(),
		End:        end.UnixNano(),
		ReportType: reportType,
	}

	rs, err := c.TicketTotals(&q)
	if err != nil {
		return fmt.Errorf("error getting report from the API: %w", err)
	}

	reports := make([]TicketReport, len(rs))
	for i, r := range rs {
		reports[i] = aToTicketReport(r)
	}

	for _, t := range reports {
		u.Displayf("%s - %s\n", t.TicketID, t.Description)

		if t.TimeTotal != 0.0 {
			u.Displayf("Time: %s\n", formatHoursMinutes(t.TimeTotal))
		}

		for _, total := range t.TimeTotals {
			u.Displayf(
				"  %s - %s: %s\n",
				display.ShortDateTimeStr(&total.StartTime, u.Location()),
				display.ShortDateTimeStr(&total.EndTime, u.Location()),
				formatHoursMinutes(total.Total),
			)
		}

		if t.AmountTotal != 0.0 {
			u.Displayf("Amount: %.2f\n", t.AmountTotal)
		}

		for _, total := range t.AmountTotals {
			u.Displayf(
				"  %s - %s: %.2f\n",
				display.ShortDateTimeStr(&total.StartTime, u.Location()),
				display.ShortDateTimeStr(&total.EndTime, u.Location()),
				total.Total,
			)
		}

		u.Displayln("#################")
	}

	return nil
}

func aToTicketReport(a *api.TotalReport) TicketReport {
	r := TicketReport{
		TicketID:    a.GetTicketId(),
		Description: a.GetDescription(),
		TimeTotal:   a.GetTimeTotal(),
		AmountTotal: a.GetAmountTotal(),
	}

	for _, t := range a.GetTimeTotals() {
		r.TimeTotals = append(r.TimeTotals, Total{
			StartTime: time.Unix(0, t.GetStartTime()),
			EndTime:   time.Unix(0, t.GetEndTime()),
			Total:     t.GetTotal(),
		})
	}

	for _, t := range a.GetAmountTotals() {
		r.AmountTotals = append(r.AmountTotals, Total{
			StartTime: time.Unix(0, t.GetStartTime()),
			EndTime:   time.Unix(0, t.GetEndTime()),
			Total:     t.GetTotal(),
		})
	}

	return r
}

const minutesPerHour = 60

func formatHoursMinutes(hours float64) string {
	h := int(hours)
	m := int((hours - float64(h)) * minutesPerHour)

	return fmt.Sprintf("%d:%02d", h, m)
}
