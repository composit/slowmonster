package web

import (
	"net/http"
	"sort"
	"strconv"
	"time"

	"github.com/google/uuid"

	"git.sr.ht/~mr_mattr/slowmonster/internal/tickets"
)

// priorityCount is one row on the priorities index page.
type priorityCount struct {
	Level int64
	Count int
}

// priorityRow is one row on a single priority page: the ticket plus its
// ancestor chain (root → immediate parent) for breadcrumb display.
type priorityRow struct {
	Ancestors []tickets.Ticket
	Ticket    tickets.Ticket
}

// prioritiesIndex renders the index of priority levels at which the user has
// at least one open ticket.
func (h *handlers) prioritiesIndex(w http.ResponseWriter, r *http.Request) {
	userID := userIDFromRequest(r)

	all, err := tickets.GetTicketsByUserID(r.Context(), userID)
	if err != nil {
		h.serverError(r.Context(), w, "loading tickets", err)

		return
	}

	now := time.Now()
	open := filterOpen(all)
	levels := bucketByPriority(open, now)

	h.render(w, r, "priorities_list_page.html", pageData{
		Title:              "Priorities",
		ActiveNav:          "priorities",
		PriorityLevels:     levels,
		UnprioritizedCount: len(unprioritizedTickets(open, now)),
		UnstartedCount:     len(unstartedTickets(open, now)),
	})
}

// priorityPage renders a flat list of all open tickets displayed at priority level N.
func (h *handlers) priorityPage(w http.ResponseWriter, r *http.Request) {
	userID := userIDFromRequest(r)

	level, err := strconv.ParseInt(r.PathValue("n"), 10, 64)
	if err != nil || level <= 0 {
		http.NotFound(w, r)

		return
	}

	all, err := tickets.GetTicketsByUserID(r.Context(), userID)
	if err != nil {
		h.serverError(r.Context(), w, "loading tickets", err)

		return
	}

	matches := matchingPriorityTickets(filterOpen(all), level, time.Now())

	ids := make([]uuid.UUID, 0, len(matches))
	for i := range matches {
		ids = append(ids, matches[i].ID)
	}

	ancestorsByID, err := tickets.GetAncestorsForMany(r.Context(), userID, ids)
	if err != nil {
		h.serverError(r.Context(), w, "loading breadcrumb ancestors", err)

		return
	}

	rows := buildPriorityRows(matches, ancestorsByID)
	sortPriorityRowsByOrder(rows)

	data := pageData{
		Title:         "Priority",
		ActiveNav:     "priorities",
		PriorityLevel: level,
		PriorityRows:  rows,
	}

	if isHTMX(r) {
		h.render(w, r, "priority_swap", data)

		return
	}

	h.render(w, r, "priority_page.html", data)
}

// unprioritizedPage renders a flat list of all open tickets in the unprioritized
// display group.
func (h *handlers) unprioritizedPage(w http.ResponseWriter, r *http.Request) {
	h.groupPage(w, r, groupPageConfig{
		title:    "Unprioritized",
		filter:   unprioritizedTickets,
		swapName: "unprioritized_swap",
		pageName: "unprioritized_page.html",
	})
}

// unstartedPage renders a flat list of all open tickets whose start_time is
// in the future, soonest first.
func (h *handlers) unstartedPage(w http.ResponseWriter, r *http.Request) {
	h.groupPage(w, r, groupPageConfig{
		title:    "Unstarted",
		filter:   unstartedTickets,
		swapName: "unstarted_swap",
		pageName: "unstarted_page.html",
	})
}

// groupPageConfig parameterises groupPage for a specific priority-group display.
type groupPageConfig struct {
	title    string
	filter   func(open []tickets.Ticket, now time.Time) []tickets.Ticket
	swapName string
	pageName string
}

// groupPage is the shared implementation for priority-group pages (unprioritized,
// unstarted). It loads all open tickets, applies the group filter, fetches
// ancestors, and renders either the htmx swap template or the full page.
func (h *handlers) groupPage(w http.ResponseWriter, r *http.Request, cfg groupPageConfig) {
	userID := userIDFromRequest(r)

	all, err := tickets.GetTicketsByUserID(r.Context(), userID)
	if err != nil {
		h.serverError(r.Context(), w, "loading tickets", err)

		return
	}

	matches := cfg.filter(filterOpen(all), time.Now())

	ids := make([]uuid.UUID, 0, len(matches))
	for i := range matches {
		ids = append(ids, matches[i].ID)
	}

	ancestorsByID, err := tickets.GetAncestorsForMany(r.Context(), userID, ids)
	if err != nil {
		h.serverError(r.Context(), w, "loading breadcrumb ancestors", err)

		return
	}

	rows := buildPriorityRows(matches, ancestorsByID)
	sortPriorityRows(rows)

	data := pageData{
		Title:        cfg.title,
		ActiveNav:    "priorities",
		PriorityRows: rows,
	}

	if isHTMX(r) {
		h.render(w, r, cfg.swapName, data)

		return
	}

	h.render(w, r, cfg.pageName, data)
}

// matchingPriorityTickets returns the open tickets displayed at priority
// level.
func matchingPriorityTickets(open []tickets.Ticket, level int64, now time.Time) []tickets.Ticket {
	matches := make([]tickets.Ticket, 0)

	for i := range open {
		g := tickets.Group(&open[i], now)
		if g.Kind == tickets.GroupNumbered && g.Level == level {
			matches = append(matches, open[i])
		}
	}

	return matches
}

// unprioritizedTickets returns the open, started tickets with no explicit
// priority.
func unprioritizedTickets(open []tickets.Ticket, now time.Time) []tickets.Ticket {
	return ticketsInGroup(open, tickets.GroupUnprioritized, now)
}

// unstartedTickets returns the open tickets whose start_time is in the
// future, regardless of stored priority.
func unstartedTickets(open []tickets.Ticket, now time.Time) []tickets.Ticket {
	return ticketsInGroup(open, tickets.GroupUnstarted, now)
}

// ticketsInGroup returns the open tickets classified into kind.
func ticketsInGroup(open []tickets.Ticket, kind tickets.GroupKind, now time.Time) []tickets.Ticket {
	matches := make([]tickets.Ticket, 0)

	for i := range open {
		if tickets.Group(&open[i], now).Kind == kind {
			matches = append(matches, open[i])
		}
	}

	return matches
}

// buildPriorityRows pairs each matched ticket with its ancestor chain reversed
// to root → parent order for breadcrumb display.
func buildPriorityRows(matches []tickets.Ticket, ancestorsByID map[uuid.UUID][]tickets.Ticket) []priorityRow {
	rows := make([]priorityRow, 0, len(matches))

	for i := range matches {
		// GetAncestorsForMany returns parent → root; reverse to root → parent.
		anc := ancestorsByID[matches[i].ID]
		reversed := make([]tickets.Ticket, len(anc))

		for j := range anc {
			reversed[len(anc)-1-j] = anc[j]
		}

		rows = append(rows, priorityRow{Ticket: matches[i], Ancestors: reversed})
	}

	return rows
}

// bucketByPriority groups tickets by displayed priority level and returns the
// non-empty buckets sorted by level ascending. Tickets outside the numbered
// group (unprioritized, unstarted) are dropped.
func bucketByPriority(tix []tickets.Ticket, now time.Time) []priorityCount {
	counts := make(map[int64]int)

	for i := range tix {
		g := tickets.Group(&tix[i], now)
		if g.Kind != tickets.GroupNumbered {
			continue
		}

		counts[g.Level]++
	}

	out := make([]priorityCount, 0, len(counts))
	for level, c := range counts {
		out = append(out, priorityCount{Level: level, Count: c})
	}

	sort.Slice(out, func(i, j int) bool {
		return out[i].Level < out[j].Level
	})

	return out
}

// sortPriorityRowsByOrder orders rows within one priority level for display:
// explicit order asc (nil last), then start_time asc (nil last), then id asc.
// Unlike sortPriorityRows it honors the `order` field, so a drag-reorder on
// this page (SetTicketOrders writes a fresh 1..N sequence across the level)
// sticks on reload. Any pre-existing order values (from the CLI/priorities.md
// global sequence or per-parent child ordering) still sort deterministically;
// the first web drag replaces them with the clean per-level sequence. Rows
// with no order (nil) fall back to the same start_time/id rule sortPriorityRows
// uses.
func sortPriorityRowsByOrder(rows []priorityRow) {
	sort.SliceStable(rows, func(i, j int) bool {
		ti, tj := rows[i].Ticket, rows[j].Ticket

		if v := compareNilLastFloat(ti.Order, tj.Order); v != 0 {
			return v < 0
		}

		if v := compareNilLast(ti.StartTime, tj.StartTime); v != 0 {
			return v < 0
		}

		return ti.ID.String() < tj.ID.String()
	})
}

// sortPriorityRows orders rows for display within one priority bucket:
// start_time asc (nil last), then id asc. `order` is intentionally ignored —
// it is per-parent and not comparable across the tree.
func sortPriorityRows(rows []priorityRow) {
	sort.SliceStable(rows, func(i, j int) bool {
		ti, tj := rows[i].Ticket, rows[j].Ticket

		if v := compareNilLast(ti.StartTime, tj.StartTime); v != 0 {
			return v < 0
		}

		return ti.ID.String() < tj.ID.String()
	})
}

// compareNilLastFloat returns a negative, zero, or positive integer comparing
// two optional order values. Nil sorts after a present value (so unordered
// tickets sink below manually ordered ones in an ascending sort).
func compareNilLastFloat(a, b *float64) int {
	switch {
	case a == nil && b == nil:
		return 0
	case a == nil:
		return 1
	case b == nil:
		return -1
	case *a < *b:
		return -1
	case *a > *b:
		return 1
	}

	return 0
}

// compareNilLast returns a negative, zero, or positive integer comparing two
// optional times. Nil sorts after a present value (so it sinks to the bottom
// of an ascending sort).
func compareNilLast(a, b *time.Time) int {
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
	}

	return 0
}
