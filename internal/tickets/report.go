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

// reportAggConfig describes the table-specific parts of a totals aggregation query.
type reportAggConfig struct {
	table   string
	dateCol string
	sumExpr string
	apply   func(tt *TicketTotals, row ticketRowTotal)
}

// GetTotals returns aggregated time and amount totals for tickets within a date range.
func GetTotals(ctx context.Context, userID uuid.UUID, ticketIDs []uuid.UUID, start, end time.Time, reportType string) ([]TicketTotals, error) {
	results := map[uuid.UUID]*TicketTotals{}

	timeCfg := reportAggConfig{
		table:   "times",
		dateCol: "started_at",
		sumExpr: "SUM(EXTRACT(EPOCH FROM (COALESCE(ended_at, NOW()) - started_at)) / 3600)",
		apply: func(tt *TicketTotals, row ticketRowTotal) {
			tt.TimeTotal += row.Total
			tt.TimeTotals = append(tt.TimeTotals, ReportTotal{
				StartTime: row.PeriodStart,
				EndTime:   row.PeriodEnd,
				Total:     row.Total,
			})
		},
	}

	amountCfg := reportAggConfig{
		table:   "amounts",
		dateCol: "amounted_at",
		sumExpr: "SUM(amount)",
		apply: func(tt *TicketTotals, row ticketRowTotal) {
			tt.AmountTotal += row.Total
			tt.AmountTotals = append(tt.AmountTotals, ReportTotal{
				StartTime: row.PeriodStart,
				EndTime:   row.PeriodEnd,
				Total:     row.Total,
			})
		},
	}

	if err := aggregateTotals(ctx, userID, ticketIDs, start, end, reportType, results, timeCfg); err != nil {
		return nil, fmt.Errorf("getting time totals: %w", err)
	}

	if err := aggregateTotals(ctx, userID, ticketIDs, start, end, reportType, results, amountCfg); err != nil {
		return nil, fmt.Errorf("getting amount totals: %w", err)
	}

	totals := make([]TicketTotals, 0, len(results))
	for _, t := range results {
		totals = append(totals, *t)
	}

	return totals, nil
}

func aggregateTotals(ctx context.Context, userID uuid.UUID, ticketIDs []uuid.UUID, start, end time.Time, reportType string, results map[uuid.UUID]*TicketTotals, cfg reportAggConfig) error {
	args := pgx.NamedArgs{
		"user_id": userID,
		"start":   start,
		"end":     end,
	}

	selectCols := periodColumns(cfg.dateCol, reportType, start, end)
	queryStr := buildTotalsQuery(cfg.table, cfg.dateCol, selectCols, cfg.sumExpr, ticketIDs, reportType, args)

	rows, err := database.Pool.Query(ctx, queryStr, args)
	if err != nil {
		return fmt.Errorf("querying %s totals: %w", cfg.table, err)
	}

	rowTotals, err := pgx.CollectRows(rows, pgx.RowToStructByName[ticketRowTotal])
	if err != nil {
		return fmt.Errorf("collecting %s total rows: %w", cfg.table, err)
	}

	for _, row := range rowTotals {
		tt := ensureTicket(results, row.TicketID, row.Description)
		cfg.apply(tt, row)
	}

	return nil
}

// buildTotalsQuery constructs the aggregation SQL for a time/amount totals report.
// When ticketIDs is non-empty, the query rolls each selected ticket's descendants up
// into that ticket's totals via a recursive CTE and sets args["ticket_ids"].
// When empty, it falls back to one row per ticket with no rollup.
func buildTotalsQuery(table, dateCol, selectCols, sumExpr string, ticketIDs []uuid.UUID, reportType string, args pgx.NamedArgs) string {
	if len(ticketIDs) > 0 {
		args["ticket_ids"] = ticketIDs

		return fmt.Sprintf(`WITH RECURSIVE subtree AS (
			SELECT id AS root_id, id AS ticket_id FROM tickets
			WHERE id = ANY(@ticket_ids) AND user_id = @user_id
			UNION ALL
			SELECT s.root_id, t.id FROM tickets t
			JOIN subtree s ON t.parent_id = s.ticket_id
			WHERE t.user_id = @user_id
		)
		SELECT subtree.root_id AS ticket_id,
			tickets.description,
			%[2]s
			%[3]s AS total
		FROM %[1]s
		JOIN subtree ON %[1]s.ticket_id = subtree.ticket_id
		LEFT OUTER JOIN tickets ON tickets.id = subtree.root_id
		WHERE %[1]s.user_id = @user_id
			AND %[4]s >= @start
			AND %[4]s < @end
		GROUP BY %[5]s
		ORDER BY subtree.root_id, period_start`,
			table, selectCols, sumExpr, dateCol,
			groupByColumns("subtree.root_id", reportType))
	}

	return fmt.Sprintf(`SELECT %[1]s.ticket_id,
		tickets.description,
		%[2]s
		%[3]s AS total
	FROM %[1]s
	LEFT OUTER JOIN tickets ON %[1]s.ticket_id = tickets.id
	WHERE %[1]s.user_id = @user_id
		AND %[4]s >= @start
		AND %[4]s < @end
	GROUP BY %[5]s
	ORDER BY %[1]s.ticket_id, period_start`,
		table, selectCols, sumExpr, dateCol,
		groupByColumns(table+".ticket_id", reportType))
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
