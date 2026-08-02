package invoice

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"

	"git.sr.ht/~mr_mattr/slowmonster/internal/auth"
	"git.sr.ht/~mr_mattr/slowmonster/internal/tickets"
	"git.sr.ht/~mr_mattr/slowmonster/internal/timezones"
)

const secondsPerHour = 3600

// Line is one invoice row: a direct child ticket with non-zero activity in
// the invoice period.
type Line struct {
	Description string
	TicketID    uuid.UUID
	TimeHours   float64
	AmountTotal float64
}

// Invoice is the full result for one (parent, month) pair.
type Invoice struct {
	TicketDescription string
	PeriodStart       time.Time
	PeriodEnd         time.Time
	Lines             []Line
	TicketID          uuid.UUID
}

// BuildLines converts per-ticket totals into invoice lines. Rows with zero
// time AND zero amount are dropped; the result is sorted by description
// (case-insensitive) for stable invoice output.
func BuildLines(totals []tickets.TicketTotals) []Line {
	out := make([]Line, 0, len(totals))

	for _, t := range totals {
		if t.TimeTotal == 0 && t.AmountTotal == 0 {
			continue
		}

		out = append(out, Line{
			TicketID:    t.TicketID,
			Description: t.Description,
			TimeHours:   t.TimeTotal / secondsPerHour,
			AmountTotal: t.AmountTotal,
		})
	}

	sort.SliceStable(out, func(i, j int) bool {
		return strings.ToLower(out[i].Description) < strings.ToLower(out[j].Description)
	})

	return out
}

// Generate builds the invoice for parentTicketID covering the given calendar
// month in the calling user's configured timezone (UTC if unset). Direct
// children of parentTicketID are listed; each child's totals roll up its own
// descendants via tickets.GetTotals. Children with zero activity are
// implicitly excluded — GetTotals only returns rows for tickets with at least
// one time/amount entry in the window.
func Generate(ctx context.Context, userID, parentTicketID uuid.UUID, year int, month time.Month) (Invoice, error) {
	parent, err := tickets.GetTicketByID(ctx, userID, parentTicketID)
	if err != nil {
		return Invoice{}, fmt.Errorf("loading parent ticket: %w", err)
	}

	user, err := auth.GetUserByID(ctx, userID)
	if err != nil {
		return Invoice{}, fmt.Errorf("loading user: %w", err)
	}

	loc := timezones.Load(ctx, user.Timezone)

	start, end, err := MonthRange(loc, year, month)
	if err != nil {
		return Invoice{}, fmt.Errorf("computing month range: %w", err)
	}

	children, err := tickets.GetTicketsByParent(ctx, userID, &parentTicketID)
	if err != nil {
		return Invoice{}, fmt.Errorf("loading children: %w", err)
	}

	out := Invoice{
		TicketID:          parent.ID,
		TicketDescription: parent.Description,
		PeriodStart:       start,
		PeriodEnd:         end,
	}

	if len(children) == 0 {
		return out, nil
	}

	childIDs := make([]uuid.UUID, len(children))
	for i := range children {
		childIDs[i] = children[i].ID
	}

	totals, err := tickets.GetTotals(ctx, userID, childIDs, start, end, "total")
	if err != nil {
		return Invoice{}, fmt.Errorf("computing totals: %w", err)
	}

	out.Lines = BuildLines(totals)

	return out, nil
}
