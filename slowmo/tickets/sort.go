package tickets

import (
	"sort"
	"time"

	"git.sr.ht/~mr_mattr/slowmonster/api"
)

// SortForDisplay sorts tickets using the same grouping strategy as the reorder
// session: effective priority (considering explicit priority, due dates, and
// start times), then by order within each group, then by ID.
func SortForDisplay(tix []*api.Ticket, now time.Time) {
	oneWeek := now.Add(7 * 24 * time.Hour)

	sort.SliceStable(tix, func(i, j int) bool {
		pi, hi := apiEffectivePriority(tix[i], now, oneWeek)
		pj, hj := apiEffectivePriority(tix[j], now, oneWeek)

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
//   - Priority 1: explicit priority=1 or due within 7 days
//   - Priority 2: explicit priority=2 or start_time <= now
//   - Priority N (N>=3): explicit priority=N
//   - Unprioritized: everything else (hasPriority=false)
func apiEffectivePriority(t *api.Ticket, now, oneWeek time.Time) (priority int64, hasPriority bool) {
	if t.Priority != nil && t.GetPriority() == 1 {
		return 1, true
	}

	if t.DueDate != nil && !time.Unix(0, t.GetDueDate()).After(oneWeek) {
		return 1, true
	}

	if t.Priority != nil && t.GetPriority() == 2 {
		return 2, true
	}

	if t.StartTime != nil && !time.Unix(0, t.GetStartTime()).After(now) {
		return 2, true
	}

	if t.Priority != nil && t.GetPriority() >= 3 {
		return t.GetPriority(), true
	}

	return 0, false
}
