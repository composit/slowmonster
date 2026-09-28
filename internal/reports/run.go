package reports

import (
	"context"
	"fmt"
	"sort"
	"time"

	"github.com/google/uuid"

	"git.sr.ht/~mr_mattr/slowmonster/internal/auth"
	"git.sr.ht/~mr_mattr/slowmonster/internal/tickets"
	"git.sr.ht/~mr_mattr/slowmonster/internal/timezones"
)

// Executed is the result of running one report definition.
type Executed struct {
	GeneratedAt time.Time
	Name        string
	Entries     []ExecutedEntry
}

// ExecutedEntry is one entry's evaluated result, paired with its definition.
// Time-metric Goal and Value are seconds (seconds per day for "average" style).
// Today is the raw subtree total since local midnight in the user's timezone
// (seconds for the time metric); it is never averaged.
type ExecutedEntry struct {
	TicketDescription string
	Metric            string
	Style             string
	TicketID          uuid.UUID
	PeriodWeeks       int32
	Goal              float64
	Value             float64
	Today             float64
}

const daysPerWeek = 7

// WindowFor returns the rolling window duration and the integer day count
// (denominator for "average" style) for a period given in weeks. Non-positive
// values return (0, 0).
func WindowFor(weeks int32) (time.Duration, int) { //nolint:gocritic // unnamedResult: (window duration, day count) result types are self-evident
	if weeks <= 0 {
		return 0, 0
	}

	days := int(weeks) * daysPerWeek

	return time.Duration(days) * 24 * time.Hour, days
}

// StartOfDay returns local midnight of now's calendar day in loc.
func StartOfDay(now time.Time, loc *time.Location) time.Time {
	y, m, d := now.In(loc).Date()

	return time.Date(y, m, d, 0, 0, 0, 0, loc)
}

// DeriveValue converts a raw total to a per-entry value based on style.
// "average" divides by the day count; "total" (and anything else) is a passthrough.
func DeriveValue(style string, days int, raw float64) float64 {
	if style == styleAverage && days > 0 {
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

	loc, err := userLocation(ctx, userID)
	if err != nil {
		return nil, err
	}

	now := time.Now().UTC()

	out := make([]Executed, 0, len(defs))
	for i := range defs {
		ex, err := runOne(ctx, userID, &defs[i], now, loc)
		if err != nil {
			return nil, fmt.Errorf("running %q: %w", defs[i].Name, err)
		}

		out = append(out, ex)
	}

	return out, nil
}

// RunOne executes a single report definition at the current wall-clock time.
// Use this when the caller already has the *Report (e.g., from GetByName) and
// only needs one Executed result.
func RunOne(ctx context.Context, userID uuid.UUID, def *Report) (Executed, error) {
	loc, err := userLocation(ctx, userID)
	if err != nil {
		return Executed{}, err
	}

	return runOne(ctx, userID, def, time.Now().UTC(), loc)
}

// userLocation loads the user's configured timezone (UTC if unset), used to
// find local midnight for the Today column.
func userLocation(ctx context.Context, userID uuid.UUID) (*time.Location, error) {
	user, err := auth.GetUserByID(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("loading user: %w", err)
	}

	return timezones.Load(ctx, user.Timezone), nil
}

func runOne(ctx context.Context, userID uuid.UUID, def *Report, now time.Time, loc *time.Location) (Executed, error) {
	dayStart := StartOfDay(now, loc)

	out := Executed{
		Name:        def.Name,
		GeneratedAt: now,
		Entries:     make([]ExecutedEntry, 0, len(def.Entries)),
	}

	for i := range def.Entries {
		ee, err := runEntry(ctx, userID, &def.Entries[i], now, dayStart)
		if err != nil {
			return Executed{}, err
		}

		out.Entries = append(out.Entries, ee)
	}

	return out, nil
}

// GeneratedAtPtr returns a pointer to the report's generation time. Templates
// using `formatDateTime` require a pointer.
func (e *Executed) GeneratedAtPtr() *time.Time {
	return &e.GeneratedAt
}

// EntriesByPercent returns the entries sorted ascending by Percent
// (value/goal). Used by the HTML and Markdown renderers to put the
// most-behind-goal rows first.
func (e *Executed) EntriesByPercent() []ExecutedEntry {
	out := make([]ExecutedEntry, len(e.Entries))
	copy(out, e.Entries)

	sort.SliceStable(out, func(i, j int) bool {
		return Percent(out[i].Value, out[i].Goal) < Percent(out[j].Value, out[j].Goal)
	})

	return out
}

func runEntry(ctx context.Context, userID uuid.UUID, e *Entry, now, dayStart time.Time) (ExecutedEntry, error) {
	if err := ValidateMetric(e.Metric); err != nil {
		return ExecutedEntry{}, err
	}

	dur, days := WindowFor(e.PeriodWeeks)
	start := now.Add(-dur)

	totals, err := tickets.GetTotals(ctx, userID, []uuid.UUID{e.TicketID}, start, now, styleTotal)
	if err != nil {
		return ExecutedEntry{}, fmt.Errorf("getting totals: %w", err)
	}

	todayTime, todayAmount, err := tickets.GetClippedTotals(ctx, userID, e.TicketID, dayStart, now)
	if err != nil {
		return ExecutedEntry{}, fmt.Errorf("getting today totals: %w", err)
	}

	var (
		raw         float64
		today       float64
		description string
	)

	switch e.Metric {
	case metricTime:
		today = todayTime
	case metricAmount:
		today = todayAmount
	default:
		return ExecutedEntry{}, fmt.Errorf("%w: %q", ErrInvalidMetric, e.Metric)
	}

	if len(totals) > 0 {
		description = totals[0].Description

		if e.Metric == metricTime {
			raw = totals[0].TimeTotal
		} else {
			raw = totals[0].AmountTotal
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
		PeriodWeeks:       e.PeriodWeeks,
		Goal:              e.Goal,
		Value:             DeriveValue(e.Style, days, raw),
		Today:             today,
	}, nil
}
