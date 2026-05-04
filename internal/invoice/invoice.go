package invoice

import (
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"

	"git.sr.ht/~mr_mattr/slowmonster/internal/tickets"
)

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
			TimeHours:   t.TimeTotal,
			AmountTotal: t.AmountTotal,
		})
	}

	sort.SliceStable(out, func(i, j int) bool {
		return strings.ToLower(out[i].Description) < strings.ToLower(out[j].Description)
	})

	return out
}
