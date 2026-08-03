package tickets

import (
	"sort"
	"time"

	"git.sr.ht/~mr_mattr/slowmonster/api"
)

// groupKind identifies which display group a ticket belongs to. Declaration
// order is display order: numbered priorities, then unprioritized, then
// unstarted.
type groupKind int

const (
	groupNumbered groupKind = iota
	groupUnprioritized
	groupUnstarted
)

// displayGroup is the display classification of an API ticket. level is
// meaningful only when kind is groupNumbered.
type displayGroup struct {
	kind  groupKind
	level int64
}

// apiGroup classifies an API ticket for display, mirroring
// internal/tickets.Group: a future start_time means unstarted regardless of
// stored priority; otherwise the explicit priority, or unprioritized without
// one.
func apiGroup(t *api.Ticket, now time.Time) displayGroup {
	switch {
	case startsAfter(t, now):
		return displayGroup{kind: groupUnstarted}
	case t.Priority != nil && t.GetPriority() >= 1:
		return displayGroup{kind: groupNumbered, level: t.GetPriority()}
	default:
		return displayGroup{kind: groupUnprioritized}
	}
}

// startsAfter reports whether the ticket's start time is strictly after now.
func startsAfter(t *api.Ticket, now time.Time) bool {
	return t.StartTime != nil && time.Unix(0, t.GetStartTime()).After(now)
}

// SortForDisplay sorts tickets for display: by group (numbered priorities,
// then unprioritized, then unstarted), by level within numbered groups, by
// start_time then ID within the unstarted group, and by order then ID
// otherwise.
func SortForDisplay(tix []*api.Ticket, now time.Time) {
	sort.SliceStable(tix, func(i, j int) bool {
		gi, gj := apiGroup(tix[i], now), apiGroup(tix[j], now)

		if gi.kind != gj.kind {
			return gi.kind < gj.kind
		}

		if gi.kind == groupNumbered && gi.level != gj.level {
			return gi.level < gj.level
		}

		return lessWithinAPIGroup(gi.kind, tix[i], tix[j])
	})
}

// lessWithinAPIGroup breaks ties between two tickets in the same group:
// start_time then ID for unstarted; order (nil last) then ID otherwise.
func lessWithinAPIGroup(kind groupKind, a, b *api.Ticket) bool {
	// Unstarted tickets always have a start time (that's what makes them
	// unstarted), so GetStartTime's zero-for-nil never misorders here.
	if kind == groupUnstarted {
		if a.GetStartTime() != b.GetStartTime() {
			return a.GetStartTime() < b.GetStartTime()
		}

		return a.GetId() < b.GetId()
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

	return a.GetId() < b.GetId()
}
