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
	reportTotal   = "total"
	reportDaily   = "daily"
	reportWeekly  = "weekly"
	reportMonthly = "monthly"
	reportAverage = "average"
)

// averageWindows lists the rolling windows used by the "average" report type,
// anchored at the end time and measured in fixed wall-clock durations.
var averageWindows = []time.Duration{ //nolint:gochecknoglobals // read-only window list
	24 * time.Hour,
	7 * 24 * time.Hour,
	30 * 24 * time.Hour,
}

// ReportTotal is the total time or amount between two times. Time totals are in seconds.
type ReportTotal struct {
	StartTime time.Time `db:"period_start"`
	EndTime   time.Time `db:"period_end"`
	Total     float64   `db:"total"`
}

// TicketTotals holds the aggregated time and amount data for a single ticket.
// Time values (TimeTotal and TimeTotals entries) are in seconds.
type TicketTotals struct {
	Description  string
	TimeTotals   []ReportTotal
	AmountTotals []ReportTotal
	TicketID     uuid.UUID
	TimeTotal    float64 // seconds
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
	apply   func(tt *TicketTotals, row ticketRowTotal)
	table   string
	dateCol string
	sumExpr string
}

func timeAggCfg() reportAggConfig {
	return reportAggConfig{
		table:   "times",
		dateCol: "started_at",
		sumExpr: "SUM(EXTRACT(EPOCH FROM (COALESCE(ended_at, NOW()) - started_at)))",
		apply: func(tt *TicketTotals, row ticketRowTotal) {
			tt.TimeTotal += row.Total
			tt.TimeTotals = append(tt.TimeTotals, ReportTotal{
				StartTime: row.PeriodStart,
				EndTime:   row.PeriodEnd,
				Total:     row.Total,
			})
		},
	}
}

func amountAggCfg() reportAggConfig {
	return reportAggConfig{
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
}

// GetTotals returns aggregated time and amount totals for tickets within a
// date range. Time totals are in seconds.
func GetTotals(ctx context.Context, userID uuid.UUID, ticketIDs []uuid.UUID, start, end time.Time, reportType string) ([]TicketTotals, error) {
	results := map[uuid.UUID]*TicketTotals{}

	if reportType == reportAverage {
		return getAverages(ctx, userID, ticketIDs, end)
	}

	if err := aggregateTotals(ctx, userID, ticketIDs, start, end, reportType, results, timeAggCfg()); err != nil {
		return nil, fmt.Errorf("getting time totals: %w", err)
	}

	if err := aggregateTotals(ctx, userID, ticketIDs, start, end, reportType, results, amountAggCfg()); err != nil {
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

// subtreeCTE is a recursive CTE mapping each ticket in @ticket_ids (owned by
// @user_id) to itself and all of its descendants, as (root_id, ticket_id) rows.
const subtreeCTE = `WITH RECURSIVE subtree AS (
			SELECT id AS root_id, id AS ticket_id FROM tickets
			WHERE id = ANY(@ticket_ids) AND user_id = @user_id
			UNION ALL
			SELECT s.root_id, t.id FROM tickets t
			JOIN subtree s ON t.parent_id = s.ticket_id
			WHERE t.user_id = @user_id
		)`

// clippedTotalsQuery sums ticketID's subtree activity within [@start, @end).
// Time entries are clipped to the window (a running timer counts up to @end),
// so an entry straddling @start contributes only its in-window portion.
const clippedTotalsQuery = subtreeCTE + `
		SELECT
			(SELECT COALESCE(SUM(EXTRACT(EPOCH FROM (
					LEAST(COALESCE(times.ended_at, @end), @end) - GREATEST(times.started_at, @start)
				))), 0)::float8
			FROM times
			JOIN subtree ON times.ticket_id = subtree.ticket_id
			WHERE times.user_id = @user_id
				AND times.started_at < @end
				AND COALESCE(times.ended_at, @end) > @start) AS time_total,
			(SELECT COALESCE(SUM(amounts.amount), 0)::float8
			FROM amounts
			JOIN subtree ON amounts.ticket_id = subtree.ticket_id
			WHERE amounts.user_id = @user_id
				AND amounts.amounted_at >= @start
				AND amounts.amounted_at < @end) AS amount_total`

// GetClippedTotals returns the time (seconds) and amount totals for ticketID
// and its descendants within [start, end). Unlike GetTotals, time entries are
// clipped to the window rather than bucketed by started_at, and a running
// timer counts up to end. Tickets with no activity return zeros.
func GetClippedTotals(ctx context.Context, userID, ticketID uuid.UUID, start, end time.Time) (float64, float64, error) { //nolint:gocritic // unnamedResult: (time seconds, amount) documented above
	args := pgx.NamedArgs{
		"user_id":    userID,
		"ticket_ids": []uuid.UUID{ticketID},
		"start":      start,
		"end":        end,
	}

	var timeSeconds, amount float64

	err := database.Pool.QueryRow(ctx, clippedTotalsQuery, args).Scan(&timeSeconds, &amount)
	if err != nil {
		return 0, 0, fmt.Errorf("querying clipped totals: %w", err)
	}

	return timeSeconds, amount, nil
}

// buildTotalsQuery constructs the aggregation SQL for a time/amount totals report.
// When ticketIDs is non-empty, the query rolls each selected ticket's descendants up
// into that ticket's totals via a recursive CTE and sets args["ticket_ids"].
// When empty, it falls back to one row per ticket with no rollup.
func buildTotalsQuery(table, dateCol, selectCols, sumExpr string, ticketIDs []uuid.UUID, reportType string, args pgx.NamedArgs) string {
	if len(ticketIDs) > 0 {
		args["ticket_ids"] = ticketIDs

		return fmt.Sprintf(subtreeCTE+`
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

// getAverages returns per-window totals for each ticket's time and amount
// activity in the last 1, 7, and 30 days ending at the anchor.
//
// It reuses aggregateTotals with reportTotal for each window so subtree
// rollup and the established query path apply unchanged.
func getAverages(ctx context.Context, userID uuid.UUID, ticketIDs []uuid.UUID, anchor time.Time) ([]TicketTotals, error) {
	results := map[uuid.UUID]*TicketTotals{}

	for _, dur := range averageWindows {
		windowStart := anchor.Add(-dur)

		if err := aggregateTotals(ctx, userID, ticketIDs, windowStart, anchor, reportTotal, results, timeAggCfg()); err != nil {
			return nil, fmt.Errorf("getting time totals for %s window: %w", dur, err)
		}

		if err := aggregateTotals(ctx, userID, ticketIDs, windowStart, anchor, reportTotal, results, amountAggCfg()); err != nil {
			return nil, fmt.Errorf("getting amount totals for %s window: %w", dur, err)
		}
	}

	padAverageWindows(results, anchor)

	totals := make([]TicketTotals, 0, len(results))
	for _, t := range results {
		totals = append(totals, *t)
	}

	return totals, nil
}

// padAverageWindows ensures every ticket has exactly three rows per
// aggregation (in 1d → 7d → 30d order), but only when that aggregation
// already has at least one row. Scalars are reset since there is no
// meaningful single total across three overlapping windows.
func padAverageWindows(results map[uuid.UUID]*TicketTotals, anchor time.Time) {
	for _, tt := range results {
		tt.TimeTotal = 0
		tt.AmountTotal = 0

		if len(tt.TimeTotals) > 0 {
			tt.TimeTotals = padWindows(tt.TimeTotals, anchor)
		}

		if len(tt.AmountTotals) > 0 {
			tt.AmountTotals = padWindows(tt.AmountTotals, anchor)
		}
	}
}

// padWindows returns a slice of exactly len(averageWindows) ReportTotals in
// 1d → 7d → 30d order. Missing windows are filled with zero totals covering
// the correct range.
func padWindows(existing []ReportTotal, anchor time.Time) []ReportTotal {
	byDuration := map[time.Duration]ReportTotal{}
	for _, r := range existing {
		byDuration[r.EndTime.Sub(r.StartTime)] = r
	}

	padded := make([]ReportTotal, 0, len(averageWindows))
	for _, dur := range averageWindows {
		if r, ok := byDuration[dur]; ok {
			padded = append(padded, r)

			continue
		}

		padded = append(padded, ReportTotal{
			StartTime: anchor.Add(-dur),
			EndTime:   anchor,
			Total:     0,
		})
	}

	return padded
}
