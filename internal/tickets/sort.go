package tickets

import (
	"sort"
	"time"
)

// SortForDisplay sorts tickets using the same grouping strategy as the CLI
// reorder session: effective priority (considering explicit priority and start
// times), then by order within each group, then by ID.
func SortForDisplay(tix []Ticket, now time.Time) {
	sort.SliceStable(tix, func(i, j int) bool {
		pi, hi := EffectivePriority(&tix[i], now)
		pj, hj := EffectivePriority(&tix[j], now)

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
//   - Priority 1: explicit priority=1
//   - Priority 2: explicit priority=2 or start_time <= now
//   - Priority N (N>=3): explicit priority=N
//   - Unprioritized: everything else (hasPriority=false)
func EffectivePriority(t *Ticket, now time.Time) (int64, bool) {
	switch {
	case t.Priority != nil && *t.Priority == priorityOne:
		return priorityOne, true
	case isPriorityTwo(t, now):
		return priorityTwo, true
	case t.Priority != nil && *t.Priority >= explicitPriorityFloor:
		return *t.Priority, true
	default:
		return 0, false
	}
}

// isPriorityTwo reports whether the ticket belongs to the second display group:
// explicit priority 2, or a start time that has already passed.
func isPriorityTwo(t *Ticket, now time.Time) bool {
	if t.Priority != nil && *t.Priority == priorityTwo {
		return true
	}

	return t.StartTime != nil && !t.StartTime.After(now)
}
