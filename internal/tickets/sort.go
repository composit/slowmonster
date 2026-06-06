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
		pi, hi := EffectivePriority(&tix[i], now, oneWeek)
		pj, hj := EffectivePriority(&tix[j], now, oneWeek)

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

// Priority group levels used by EffectivePriority.
const (
	priorityOne           int64 = 1
	priorityTwo           int64 = 2
	explicitPriorityFloor int64 = 3
)

// EffectivePriority computes the display priority for an internal ticket,
// mirroring the groupTickets logic from the CLI reorder session:
//   - Priority 1: explicit priority=1 or due within 7 days
//   - Priority 2: explicit priority=2 or start_time <= now
//   - Priority N (N>=3): explicit priority=N
//   - Unprioritized: everything else (hasPriority=false)
func EffectivePriority(t *Ticket, now, oneWeek time.Time) (int64, bool) {
	switch {
	case isPriorityOne(t, oneWeek):
		return priorityOne, true
	case isPriorityTwo(t, now):
		return priorityTwo, true
	case t.Priority != nil && *t.Priority >= explicitPriorityFloor:
		return *t.Priority, true
	default:
		return 0, false
	}
}

// isPriorityOne reports whether the ticket belongs to the highest display group:
// explicit priority 1, or a due date within the lookahead window.
func isPriorityOne(t *Ticket, oneWeek time.Time) bool {
	if t.Priority != nil && *t.Priority == priorityOne {
		return true
	}

	return t.DueDate != nil && !t.DueDate.After(oneWeek)
}

// isPriorityTwo reports whether the ticket belongs to the second display group:
// explicit priority 2, or a start time that has already passed.
func isPriorityTwo(t *Ticket, now time.Time) bool {
	if t.Priority != nil && *t.Priority == priorityTwo {
		return true
	}

	return t.StartTime != nil && !t.StartTime.After(now)
}
