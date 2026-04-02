package api

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"

	"git.sr.ht/~mr_mattr/slowmonster/internal/tickets"
)

// Totals returns aggregated time and amount totals for tickets within a date range.
func (s *Server) Totals(ctx context.Context, q *TotalsQuery) (*TotalReports, error) {
	userID, err := getUserIDFromContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("getting user ID: %w", err)
	}

	start := time.Unix(0, q.GetStart())
	end := time.Unix(0, q.GetEnd())

	reportType := q.GetReportType()
	if reportType == "" {
		reportType = "total"
	}

	ticketIDs := make([]uuid.UUID, len(q.GetTicketIds()))

	for i, id := range q.GetTicketIds() {
		ticketIDs[i], err = uuid.Parse(id)
		if err != nil {
			return nil, fmt.Errorf("parsing ticket id: %w", err)
		}
	}

	slog.InfoContext(ctx, "generating report",
		"user_id", userID,
		"ticket_ids", ticketIDs,
		"start", start,
		"end", end,
		"report_type", reportType,
	)

	totals, err := tickets.GetTotals(ctx, userID, ticketIDs, start, end, reportType)
	if err != nil {
		return nil, fmt.Errorf("getting totals: %w", err)
	}

	reports := make([]*TotalReport, len(totals))
	for i, t := range totals {
		reports[i] = ticketTotalsToA(&t)
	}

	return &TotalReports{Reports: reports}, nil
}

func ticketTotalsToA(t *tickets.TicketTotals) *TotalReport {
	r := &TotalReport{
		TicketId:    t.TicketID.String(),
		Description: t.Description,
		TimeTotal:   t.TimeTotal,
		AmountTotal: t.AmountTotal,
	}

	for _, tt := range t.TimeTotals {
		r.TimeTotals = append(r.TimeTotals, &Total{
			StartTime: tt.StartTime.UnixNano(),
			EndTime:   tt.EndTime.UnixNano(),
			Total:     tt.Total,
		})
	}

	for _, at := range t.AmountTotals {
		r.AmountTotals = append(r.AmountTotals, &Total{
			StartTime: at.StartTime.UnixNano(),
			EndTime:   at.EndTime.UnixNano(),
			Total:     at.Total,
		})
	}

	return r
}
