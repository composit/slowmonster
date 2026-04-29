package tickets

import (
	"sort"
	"time"
)

// SortForDisplay sorts tickets using the same grouping strategy as the CLI
// reorder session: effective priority (considering explicit priority, due dates,
// and start times), then by order within each group, then by ID.
func SortForDisplay(tix []Ticket, now time.Time) {
	oneWeek := now.Add(7 * 24 * time.Hour)

	sort.SliceStable(tix, func(i, j int) bool {
		pi, hi := ticketEffectivePriority(&tix[i], now, oneWeek)
		pj, hj := ticketEffectivePriority(&tix[j], now, oneWeek)

		if hi != hj {
			return hi
		}

		if hi && pi != pj {
			return pi < pj
		}

		oi, oj := tix[i].Order, tix[j].Order
		switch {
		case oi != nil && oj != nil:
			if *oi != *oj {
				return *oi < *oj
			}
		case oi != nil:
			return true
		case oj != nil:
			return false
		}

		return tix[i].ID.String() < tix[j].ID.String()
	})
}

// ticketEffectivePriority computes the display priority for an internal ticket,
// mirroring the groupTickets logic from the CLI reorder session:
//   - Priority 1: explicit priority=1 or due within 7 days
//   - Priority 2: explicit priority=2 or start_time <= now
//   - Priority N (N>=3): explicit priority=N
//   - Unprioritized: everything else (hasPriority=false)
func ticketEffectivePriority(t *Ticket, now, oneWeek time.Time) (priority int64, hasPriority bool) {
	if t.Priority != nil && *t.Priority == 1 {
		return 1, true
	}

	if t.DueDate != nil && !t.DueDate.After(oneWeek) {
		return 1, true
	}

	if t.Priority != nil && *t.Priority == 2 {
		return 2, true
	}

	if t.StartTime != nil && !t.StartTime.After(now) {
		return 2, true
	}

	if t.Priority != nil && *t.Priority >= 3 {
		return *t.Priority, true
	}

	return 0, false
}
