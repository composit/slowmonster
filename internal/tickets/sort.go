package tickets

import (
	"sort"
	"time"
)

// SortForDisplay sorts tickets for display: by group (numbered priorities,
// then unprioritized, then unstarted), by level within numbered groups, by
// start_time then ID within the unstarted group, and by order then ID
// otherwise.
func SortForDisplay(tix []Ticket, now time.Time) {
	sort.SliceStable(tix, func(i, j int) bool {
		gi, gj := Group(&tix[i], now), Group(&tix[j], now)

		if gi.Kind != gj.Kind {
			return gi.Kind < gj.Kind
		}

		if gi.Kind == GroupNumbered && gi.Level != gj.Level {
			return gi.Level < gj.Level
		}

		return lessWithinGroup(gi.Kind, &tix[i], &tix[j])
	})
}

// lessWithinGroup compares two tickets within the same group kind.
func lessWithinGroup(kind GroupKind, a, b *Ticket) bool {
	if kind == GroupUnstarted {
		if v := compareStartTimes(a.StartTime, b.StartTime); v != 0 {
			return v < 0
		}

		return a.ID.String() < b.ID.String()
	}

	oa, ob := a.Order, b.Order
	switch {
	case oa != nil && ob != nil:
		if *oa != *ob {
			return *oa < *ob
		}
	case oa != nil:
		return true
	case ob != nil:
		return false
	}

	return a.ID.String() < b.ID.String()
}

// compareStartTimes compares two optional start times for ascending sort,
// with nil sorting last.
func compareStartTimes(a, b *time.Time) int {
	switch {
	case a == nil && b == nil:
		return 0
	case a == nil:
		return 1
	case b == nil:
		return -1
	case a.Before(*b):
		return -1
	case a.After(*b):
		return 1
	default:
		return 0
	}
}

// GroupKind identifies which display group a ticket belongs to. Declaration
// order is display order: numbered priorities, then unprioritized, then
// unstarted.
type GroupKind int

// Display group kinds, in display order.
const (
	GroupNumbered GroupKind = iota
	GroupUnprioritized
	GroupUnstarted
)

// DisplayGroup is the display classification of a ticket. Level is the
// priority level and is meaningful only when Kind is GroupNumbered.
type DisplayGroup struct {
	Kind  GroupKind
	Level int64
}

// Group classifies a ticket for display. A ticket whose start_time is in the
// future is Unstarted regardless of its stored priority; otherwise it falls
// under its explicit priority, or Unprioritized without one. Classification
// never modifies the ticket.
func Group(t *Ticket, now time.Time) DisplayGroup {
	switch {
	case t.StartTime != nil && t.StartTime.After(now):
		return DisplayGroup{Kind: GroupUnstarted}
	case t.Priority != nil && *t.Priority >= 1:
		return DisplayGroup{Kind: GroupNumbered, Level: *t.Priority}
	default:
		return DisplayGroup{Kind: GroupUnprioritized}
	}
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
