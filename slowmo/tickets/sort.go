package tickets

import (
	"sort"
	"time"

	"git.sr.ht/~mr_mattr/slowmonster/api"
)

// SortForDisplay sorts tickets using the same grouping strategy as the reorder
// session: effective priority (considering explicit priority and start times),
// then by order within each group, then by ID.
func SortForDisplay(tix []*api.Ticket, now time.Time) {
	sort.SliceStable(tix, func(i, j int) bool {
		pi, hi := apiEffectivePriority(tix[i], now)
		pj, hj := apiEffectivePriority(tix[j], now)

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

		return tix[i].GetId() < tix[j].GetId()
	})
}

// apiEffectivePriority computes the display priority for an API ticket,
// mirroring the groupTickets logic from the reorder session:
//   - Priority 1: explicit priority=1
//   - Priority 2: explicit priority=2 or start_time <= now
//   - Priority N (N>=3): explicit priority=N
//   - Unprioritized: everything else (hasPriority=false)
func apiEffectivePriority(t *api.Ticket, now time.Time) (int64, bool) {
	switch {
	case hasPriorityValue(t, priorityOne):
		return priorityOne, true
	case hasPriorityValue(t, priorityTwo) || startedBy(t, now):
		return priorityTwo, true
	case t.Priority != nil && t.GetPriority() >= priorityThree:
		return t.GetPriority(), true
	default:
		return 0, false
	}
}

// hasPriorityValue reports whether the ticket has an explicit priority of p.
func hasPriorityValue(t *api.Ticket, p int64) bool {
	return t.Priority != nil && t.GetPriority() == p
}

// startedBy reports whether the ticket's start time is on or before now.
func startedBy(t *api.Ticket, now time.Time) bool {
	return t.StartTime != nil && !time.Unix(0, t.GetStartTime()).After(now)
}
