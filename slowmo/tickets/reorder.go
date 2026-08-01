package tickets

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"

	"git.sr.ht/~mr_mattr/slowmonster/api"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/client"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/ui"
)

// ErrUnknownTicketID is returned when an edited line contains a ticket ID not in the open set.
var ErrUnknownTicketID = errors.New("unrecognized ticket ID")

const (
	sectionPrefix       = "# Priority "
	unprioritizedHeader = "# Unprioritized"
)

// Effective priority levels used when grouping tickets for display and reorder.
const (
	priorityOne   int64 = 1
	priorityTwo   int64 = 2
	priorityThree int64 = 3
)

// ticketGroup holds a section header label and the tickets in that group.
type ticketGroup struct {
	Priority *int64 // nil for unprioritized
	Tickets  []*api.Ticket
}

// ReorderTickets fetches open tickets, opens them in the user's editor
// grouped by priority sections, then calls ReorderTickets RPC with the
// new priority and order assignments.
func ReorderTickets(ctx context.Context, c client.TicketClient, u ui.Interactor) error {
	return reorderTickets(ctx, c, u, time.Now())
}

func reorderTickets(ctx context.Context, c client.TicketClient, u ui.Interactor, now time.Time) error {
	allTickets, err := c.GetTickets(ctx)
	if err != nil {
		return fmt.Errorf("fetching tickets: %w", err)
	}

	openTickets := FilterOpen(allTickets)
	if len(openTickets) == 0 {
		u.Displayln("No open tickets to reorder.")

		return nil
	}

	content := BuildReorderPage(openTickets, now, func(t *api.Ticket) string { return t.GetId() })

	edited, err := u.Edit([]byte(content), ".txt")
	if err != nil {
		return fmt.Errorf("editing ticket list: %w", err)
	}

	if string(edited) == content {
		u.Displayln("No changes made.")

		return nil
	}

	openIDs := buildIDSet(openTickets)

	orders, clearIDs, err := ParseReorderPage(string(edited), openIDs)
	if err != nil {
		return err
	}

	if err := c.ReorderTickets(ctx, orders, clearIDs); err != nil {
		return fmt.Errorf("reordering tickets: %w", err)
	}

	u.Displayf("Reordered %d tickets.\n", len(orders))

	return nil
}

// FilterOpen returns the tickets that have not been closed.
func FilterOpen(tickets []*api.Ticket) []*api.Ticket {
	open := make([]*api.Ticket, 0, len(tickets))

	for _, t := range tickets {
		if t.ClosedAt == nil {
			open = append(open, t)
		}
	}

	return open
}

// groupTickets assigns open tickets to priority groups:
//   - Priority 1: tickets with priority=1, plus tickets due within the next week
//   - Priority 2: tickets with priority=2 (not yet assigned), plus tickets with start_time <= now (not yet assigned)
//   - Priority 3: tickets with priority=3 (not yet assigned)
//   - Priority N (for N>3): tickets with priority=N (not yet assigned)
//   - Unprioritized: any remaining tickets
func groupTickets(tickets []*api.Ticket, now time.Time) []ticketGroup {
	assigned := make(map[string]bool, len(tickets))
	oneWeek := now.Add(7 * 24 * time.Hour)

	group1 := assignGroup1(tickets, assigned, oneWeek)
	group2 := assignGroup2(tickets, assigned, now)
	higherGroups := assignHigherGroups(tickets, assigned)
	unprioritized := remainingTickets(tickets, assigned)

	return assembleGroups(group1, group2, higherGroups, unprioritized)
}

// assignGroup1 collects priority-1 tickets plus tickets due within the next week.
func assignGroup1(tickets []*api.Ticket, assigned map[string]bool, oneWeek time.Time) []*api.Ticket {
	var group1 []*api.Ticket

	for _, t := range tickets {
		if assigned[t.GetId()] {
			continue
		}

		if t.Priority != nil && t.GetPriority() == priorityOne {
			group1 = append(group1, t)
			assigned[t.GetId()] = true
		}
	}

	for _, t := range tickets {
		if assigned[t.GetId()] {
			continue
		}

		if t.DueDate != nil {
			dd := time.Unix(0, t.GetDueDate())
			if !dd.After(oneWeek) {
				group1 = append(group1, t)
				assigned[t.GetId()] = true
			}
		}
	}

	return group1
}

// assignGroup2 collects priority-2 tickets plus tickets already started.
func assignGroup2(tickets []*api.Ticket, assigned map[string]bool, now time.Time) []*api.Ticket {
	var group2 []*api.Ticket

	for _, t := range tickets {
		if assigned[t.GetId()] {
			continue
		}

		if t.Priority != nil && t.GetPriority() == priorityTwo {
			group2 = append(group2, t)
			assigned[t.GetId()] = true
		}
	}

	for _, t := range tickets {
		if assigned[t.GetId()] {
			continue
		}

		if t.StartTime != nil {
			st := time.Unix(0, t.GetStartTime())
			if !st.After(now) {
				group2 = append(group2, t)
				assigned[t.GetId()] = true
			}
		}
	}

	return group2
}

// assignHigherGroups collects the remaining explicitly-prioritized tickets at
// priority levels >= 3, keyed by their priority.
func assignHigherGroups(tickets []*api.Ticket, assigned map[string]bool) map[int64][]*api.Ticket {
	maxPriority := int64(0)
	for _, t := range tickets {
		if t.Priority != nil && t.GetPriority() > maxPriority {
			maxPriority = t.GetPriority()
		}
	}

	higherGroups := make(map[int64][]*api.Ticket)

	for p := priorityThree; p <= maxPriority; p++ {
		for _, t := range tickets {
			if assigned[t.GetId()] {
				continue
			}

			if t.Priority != nil && t.GetPriority() == p {
				higherGroups[p] = append(higherGroups[p], t)
				assigned[t.GetId()] = true
			}
		}
	}

	return higherGroups
}

// remainingTickets returns the tickets that were not assigned to any group.
func remainingTickets(tickets []*api.Ticket, assigned map[string]bool) []*api.Ticket {
	var unprioritized []*api.Ticket

	for _, t := range tickets {
		if !assigned[t.GetId()] {
			unprioritized = append(unprioritized, t)
		}
	}

	return unprioritized
}

// assembleGroups builds the ordered, non-empty list of ticket groups.
func assembleGroups(group1, group2 []*api.Ticket, higherGroups map[int64][]*api.Ticket, unprioritized []*api.Ticket) []ticketGroup {
	var groups []ticketGroup

	if len(group1) > 0 {
		p := priorityOne

		SortByOrder(group1)
		groups = append(groups, ticketGroup{Priority: &p, Tickets: group1})
	}

	if len(group2) > 0 {
		p := priorityTwo

		SortByOrder(group2)
		groups = append(groups, ticketGroup{Priority: &p, Tickets: group2})
	}

	priorities := make([]int64, 0, len(higherGroups))
	for p := range higherGroups {
		priorities = append(priorities, p)
	}

	slices.Sort(priorities)

	for _, p := range priorities {
		tix := higherGroups[p]
		SortByOrder(tix)

		pp := p
		groups = append(groups, ticketGroup{Priority: &pp, Tickets: tix})
	}

	if len(unprioritized) > 0 {
		SortByOrder(unprioritized)
		groups = append(groups, ticketGroup{Priority: nil, Tickets: unprioritized})
	}

	return groups
}

// SortByOrder sorts tickets by their Order field, falling back to ID for stability.
func SortByOrder(tickets []*api.Ticket) {
	sort.SliceStable(tickets, func(i, j int) bool {
		oi, oj := tickets[i].Order, tickets[j].Order
		switch {
		case oi != nil && oj != nil:
			return *oi < *oj
		case oi != nil:
			return true
		case oj != nil:
			return false
		default:
			return tickets[i].GetId() < tickets[j].GetId()
		}
	})
}

// BuildReorderPage groups open tickets into priority sections and renders the
// editable reorder page. renderID controls how each ticket is identified on its
// line: the editor flow passes the full UUID; the sync flow passes the short ID.
func BuildReorderPage(tickets []*api.Ticket, now time.Time, renderID func(*api.Ticket) string) string {
	groups := groupTickets(tickets, now)

	return formatGroupedTickets(groups, renderID)
}

// formatGroupedTickets formats ticket groups with section headers, identifying
// each ticket with renderID.
func formatGroupedTickets(groups []ticketGroup, renderID func(*api.Ticket) string) string {
	var b strings.Builder

	for i, g := range groups {
		if i > 0 {
			b.WriteString("\n")
		}

		if g.Priority != nil {
			fmt.Fprintf(&b, "%s%d\n", sectionPrefix, *g.Priority)
		} else {
			fmt.Fprintln(&b, unprioritizedHeader)
		}

		for _, t := range g.Tickets {
			fmt.Fprintf(&b, "%s: %s\n", renderID(t), t.GetDescription())
		}
	}

	return b.String()
}

func buildIDSet(tickets []*api.Ticket) map[string]bool {
	ids := make(map[string]bool, len(tickets))

	for _, t := range tickets {
		ids[t.GetId()] = true
	}

	return ids
}

// ParseReorderPage parses edited reorder-page content with section headers.
// Returns ticket orders (with priority from section and overall order) and the
// IDs of tickets that were removed (to be cleared). The IDs in the result are
// whatever identifier appeared in the content (full UUID or short ID); callers
// using short IDs are responsible for mapping them back to full IDs.
func ParseReorderPage(content string, validIDs map[string]bool) ([]client.TicketOrder, []string, error) {
	lines := strings.Split(strings.TrimRight(content, "\n"), "\n")

	var (
		orders         []client.TicketOrder
		currentSection *int64 // nil means unprioritized section or before any header
		orderCounter   int64
		seenIDs        = make(map[string]bool)
	)

	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}

		// Check for section header
		if strings.HasPrefix(line, sectionPrefix) {
			p, err := parsePriorityHeader(line)
			if err != nil {
				continue // skip unrecognized headers
			}

			currentSection = &p

			continue
		}

		if line == unprioritizedHeader {
			currentSection = nil

			continue
		}

		// Parse ticket line
		id, _, found := strings.Cut(line, ":")
		if !found {
			continue // skip non-ticket lines
		}

		id = strings.TrimSpace(id)
		if !validIDs[id] {
			return nil, nil, fmt.Errorf("%w: %s", ErrUnknownTicketID, id)
		}

		orderCounter++
		seenIDs[id] = true

		if currentSection != nil {
			orders = append(orders, client.TicketOrder{
				TicketID: id,
				Priority: *currentSection,
				Order:    orderCounter,
			})
		}
		// Tickets in unprioritized section (currentSection == nil) or before any header
		// are not added to orders — they will be in clearIDs
	}

	return orders, collectClearIDs(validIDs, seenIDs, orders), nil
}

// collectClearIDs returns the IDs whose priority should be cleared: tickets in
// the valid set that were never seen, plus tickets that were seen only in the
// unprioritized section (and so have no entry in orders).
func collectClearIDs(validIDs, seenIDs map[string]bool, orders []client.TicketOrder) []string {
	clearIDs := findMissingIDs(validIDs, seenIDs)

	orderedSet := make(map[string]bool, len(orders))
	for _, o := range orders {
		orderedSet[o.TicketID] = true
	}

	for id := range seenIDs {
		if !orderedSet[id] {
			clearIDs = append(clearIDs, id)
		}
	}

	return clearIDs
}

func parsePriorityHeader(line string) (int64, error) {
	numStr := strings.TrimPrefix(line, sectionPrefix)
	numStr = strings.TrimSpace(numStr)

	var p int64
	if _, err := fmt.Sscanf(numStr, "%d", &p); err != nil {
		return 0, fmt.Errorf("parsing priority header %q: %w", line, err)
	}

	return p, nil
}

func findMissingIDs(allIDs, seenIDs map[string]bool) []string {
	var missing []string

	for id := range allIDs {
		if !seenIDs[id] {
			missing = append(missing, id)
		}
	}

	return missing
}
