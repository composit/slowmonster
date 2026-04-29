package reports

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"

	"git.sr.ht/~mr_mattr/slowmonster/internal/tickets"
)

// Executed is the result of running one report definition.
type Executed struct {
	GeneratedAt time.Time
	Name        string
	Entries     []ExecutedEntry
}

// ExecutedEntry is one entry's evaluated result, paired with its definition.
type ExecutedEntry struct {
	TicketDescription string
	Metric            string
	Style             string
	Period            string
	TicketID          uuid.UUID
	Goal              float64
	Value             float64
}

// WindowFor returns the rolling window duration and the integer day count
// (denominator for "average" style) for a given period. Unknown periods
// return (0, 0).
func WindowFor(period string) (time.Duration, int) {
	switch period {
	case "day":
		return 24 * time.Hour, 1
	case "week":
		return 7 * 24 * time.Hour, 7
	case "month":
		return 30 * 24 * time.Hour, 30
	case "year":
		return 365 * 24 * time.Hour, 365
	}

	return 0, 0
}

// DeriveValue converts a raw total to a per-entry value based on style.
// "average" divides by the day count; "total" (and anything else) is a passthrough.
func DeriveValue(style string, days int, raw float64) float64 {
	if style == "average" && days > 0 {
		return raw / float64(days)
	}

	return raw
}

// RunAll executes every report owned by userID at the current wall-clock
// time and returns one Executed per definition.
func RunAll(ctx context.Context, userID uuid.UUID) ([]Executed, error) {
	defs, err := List(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("loading reports: %w", err)
	}

	now := time.Now().UTC()

	out := make([]Executed, 0, len(defs))
	for i := range defs {
		ex, err := runOne(ctx, userID, &defs[i], now)
		if err != nil {
			return nil, fmt.Errorf("running %q: %w", defs[i].Name, err)
		}

		out = append(out, ex)
	}

	return out, nil
}

func runOne(ctx context.Context, userID uuid.UUID, def *Report, now time.Time) (Executed, error) {
	out := Executed{
		Name:        def.Name,
		GeneratedAt: now,
		Entries:     make([]ExecutedEntry, 0, len(def.Entries)),
	}

	for i := range def.Entries {
		ee, err := runEntry(ctx, userID, &def.Entries[i], now)
		if err != nil {
			return Executed{}, err
		}

		out.Entries = append(out.Entries, ee)
	}

	return out, nil
}

func runEntry(ctx context.Context, userID uuid.UUID, e *Entry, now time.Time) (ExecutedEntry, error) {
	if err := ValidateMetric(e.Metric); err != nil {
		return ExecutedEntry{}, err
	}

	dur, days := WindowFor(e.Period)
	start := now.Add(-dur)

	totals, err := tickets.GetTotals(ctx, userID, []uuid.UUID{e.TicketID}, start, now, "total")
	if err != nil {
		return ExecutedEntry{}, fmt.Errorf("getting totals: %w", err)
	}

	var (
		raw         float64
		description string
	)

	if len(totals) > 0 {
		description = totals[0].Description

		switch e.Metric {
		case "time":
			raw = totals[0].TimeTotal
		case "amount":
			raw = totals[0].AmountTotal
		default:
			return ExecutedEntry{}, fmt.Errorf("unknown metric %q", e.Metric)
		}
	} else {
		t, err := tickets.GetTicketByID(ctx, userID, e.TicketID)
		if err != nil {
			return ExecutedEntry{}, fmt.Errorf("getting ticket: %w", err)
		}

		description = t.Description
	}

	return ExecutedEntry{
		TicketID:          e.TicketID,
		TicketDescription: description,
		Metric:            e.Metric,
		Style:             e.Style,
		Period:            e.Period,
		Goal:              e.Goal,
		Value:             DeriveValue(e.Style, days, raw),
	}, nil
}
