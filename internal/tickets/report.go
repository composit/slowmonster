package tickets

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"git.sr.ht/~mr_mattr/slowmonster/internal/database"
)

const (
	reportDaily   = "daily"
	reportWeekly  = "weekly"
	reportMonthly = "monthly"
)

// ReportTotal is the total time or amount between two times.
type ReportTotal struct {
	StartTime time.Time `db:"period_start"`
	EndTime   time.Time `db:"period_end"`
	Total     float64   `db:"total"`
}

// TicketTotals holds the aggregated time and amount data for a single ticket.
type TicketTotals struct {
	Description  string
	TimeTotals   []ReportTotal
	AmountTotals []ReportTotal
	TicketID     uuid.UUID
	TimeTotal    float64
	AmountTotal  float64
}

// ticketRowTotal holds a single row from a time or amount aggregation query.
type ticketRowTotal struct {
	PeriodStart time.Time `db:"period_start"`
	PeriodEnd   time.Time `db:"period_end"`
	Description string    `db:"description"`
	Total       float64   `db:"total"`
	TicketID    uuid.UUID `db:"ticket_id"`
}

// GetTotals returns aggregated time and amount totals for tickets within a date range.
func GetTotals(ctx context.Context, userID uuid.UUID, ticketIDs []uuid.UUID, start, end time.Time, reportType string) ([]TicketTotals, error) {
	results := map[uuid.UUID]*TicketTotals{}

	if err := getTimeTotals(ctx, userID, ticketIDs, start, end, reportType, results); err != nil {
		return nil, fmt.Errorf("getting time totals: %w", err)
	}

	if err := getAmountTotals(ctx, userID, ticketIDs, start, end, reportType, results); err != nil {
		return nil, fmt.Errorf("getting amount totals: %w", err)
	}

	totals := make([]TicketTotals, 0, len(results))
	for _, t := range results {
		totals = append(totals, *t)
	}

	return totals, nil
}

//nolint:dupl // getTimeTotals and getAmountTotals share a pattern but operate on different tables and aggregations
func getTimeTotals(ctx context.Context, userID uuid.UUID, ticketIDs []uuid.UUID, start, end time.Time, reportType string, results map[uuid.UUID]*TicketTotals) error {
	args := pgx.NamedArgs{
		"user_id": userID,
		"start":   start,
		"end":     end,
	}

	selectCols := periodColumns("started_at", reportType, start, end)

	queryStr := fmt.Sprintf(`SELECT
		times.ticket_id,
		tickets.description,
		%s
		SUM(EXTRACT(EPOCH FROM (COALESCE(ended_at, NOW()) - started_at)) / 3600) AS total
	FROM times
	LEFT OUTER JOIN tickets ON times.ticket_id = tickets.id
	WHERE times.user_id = @user_id
		AND started_at >= @start
		AND started_at < @end`, selectCols)

	if len(ticketIDs) > 0 {
		queryStr += " AND times.ticket_id = ANY(@ticket_ids)"
		args["ticket_ids"] = ticketIDs
	}

	queryStr += " GROUP BY " + groupByColumns("times.ticket_id", reportType)
	queryStr += " ORDER BY times.ticket_id, period_start"

	rows, err := database.Pool.Query(ctx, queryStr, args)
	if err != nil {
		return fmt.Errorf("querying time totals: %w", err)
	}

	timeRows, err := pgx.CollectRows(rows, pgx.RowToStructByName[ticketRowTotal])
	if err != nil {
		return fmt.Errorf("collecting time total rows: %w", err)
	}

	for _, row := range timeRows {
		tt := ensureTicket(results, row.TicketID, row.Description)
		tt.TimeTotal += row.Total
		tt.TimeTotals = append(tt.TimeTotals, ReportTotal{
			StartTime: row.PeriodStart,
			EndTime:   row.PeriodEnd,
			Total:     row.Total,
		})
	}

	return nil
}

//nolint:dupl // getAmountTotals and getTimeTotals share a pattern but operate on different tables and aggregations
func getAmountTotals(ctx context.Context, userID uuid.UUID, ticketIDs []uuid.UUID, start, end time.Time, reportType string, results map[uuid.UUID]*TicketTotals) error {
	args := pgx.NamedArgs{
		"user_id": userID,
		"start":   start,
		"end":     end,
	}

	selectCols := periodColumns("amounted_at", reportType, start, end)

	queryStr := fmt.Sprintf(`SELECT
		amounts.ticket_id,
		tickets.description,
		%s
		SUM(amount) AS total
	FROM amounts
	LEFT OUTER JOIN tickets ON amounts.ticket_id = tickets.id
	WHERE amounts.user_id = @user_id
		AND amounted_at >= @start
		AND amounted_at < @end`, selectCols)

	if len(ticketIDs) > 0 {
		queryStr += " AND amounts.ticket_id = ANY(@ticket_ids)"
		args["ticket_ids"] = ticketIDs
	}

	queryStr += " GROUP BY " + groupByColumns("amounts.ticket_id", reportType)
	queryStr += " ORDER BY amounts.ticket_id, period_start"

	rows, err := database.Pool.Query(ctx, queryStr, args)
	if err != nil {
		return fmt.Errorf("querying amount totals: %w", err)
	}

	amountRows, err := pgx.CollectRows(rows, pgx.RowToStructByName[ticketRowTotal])
	if err != nil {
		return fmt.Errorf("collecting amount total rows: %w", err)
	}

	for _, row := range amountRows {
		tt := ensureTicket(results, row.TicketID, row.Description)
		tt.AmountTotal += row.Total
		tt.AmountTotals = append(tt.AmountTotals, ReportTotal{
			StartTime: row.PeriodStart,
			EndTime:   row.PeriodEnd,
			Total:     row.Total,
		})
	}

	return nil
}

func periodColumns(dateCol, reportType string, start, end time.Time) string {
	switch reportType {
	case reportDaily:
		return fmt.Sprintf(`date_trunc('day', %s) AS period_start,
		date_trunc('day', %s) + interval '1 day' AS period_end,`, dateCol, dateCol)
	case reportWeekly:
		return fmt.Sprintf(`date_trunc('week', %s) AS period_start,
		date_trunc('week', %s) + interval '1 week' AS period_end,`, dateCol, dateCol)
	case reportMonthly:
		return fmt.Sprintf(`date_trunc('month', %s) AS period_start,
		date_trunc('month', %s) + interval '1 month' AS period_end,`, dateCol, dateCol)
	default:
		return fmt.Sprintf(`'%s'::timestamptz AS period_start,
		'%s'::timestamptz AS period_end,`, start.Format(time.RFC3339), end.Format(time.RFC3339))
	}
}

func groupByColumns(tableTicketID, reportType string) string {
	groupBy := tableTicketID + ", tickets.description"
	if reportType == reportDaily || reportType == reportWeekly || reportType == reportMonthly {
		groupBy += ", period_start, period_end"
	}

	return groupBy
}

func ensureTicket(results map[uuid.UUID]*TicketTotals, ticketID uuid.UUID, description string) *TicketTotals {
	tt, ok := results[ticketID]
	if !ok {
		tt = &TicketTotals{
			TicketID:    ticketID,
			Description: description,
		}
		results[ticketID] = tt
	}

	return tt
}
