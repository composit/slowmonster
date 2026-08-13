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
	unstartedHeader     = "# Unstarted"
)

// ticketGroup holds one rendered section: its kind, the priority level for
// numbered sections, and the tickets in the group.
type ticketGroup struct {
	Tickets  []*api.Ticket
	Kind     groupKind
	Priority int64 // meaningful only when Kind == groupNumbered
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

// groupTickets assigns open tickets to display groups: numbered priorities
// ascending, then unprioritized, then unstarted (future start_time).
func groupTickets(tickets []*api.Ticket, now time.Time) []ticketGroup {
	numbered := make(map[int64][]*api.Ticket)

	var unprioritized, unstarted []*api.Ticket

	for _, t := range tickets {
		g := apiGroup(t, now)
		switch g.kind {
		case groupNumbered:
			numbered[g.level] = append(numbered[g.level], t)
		case groupUnprioritized:
			unprioritized = append(unprioritized, t)
		case groupUnstarted:
			unstarted = append(unstarted, t)
		}
	}

	return assembleGroups(numbered, unprioritized, unstarted)
}

// assembleGroups builds the ordered, non-empty list of ticket groups.
func assembleGroups(numbered map[int64][]*api.Ticket, unprioritized, unstarted []*api.Ticket) []ticketGroup {
	levels := make([]int64, 0, len(numbered))
	for p := range numbered {
		levels = append(levels, p)
	}

	slices.Sort(levels)

	var groups []ticketGroup

	for _, p := range levels {
		tix := numbered[p]
		SortByOrder(tix)
		groups = append(groups, ticketGroup{Kind: groupNumbered, Priority: p, Tickets: tix})
	}

	if len(unprioritized) > 0 {
		SortByOrder(unprioritized)
		groups = append(groups, ticketGroup{Kind: groupUnprioritized, Tickets: unprioritized})
	}

	if len(unstarted) > 0 {
		sortByStartTime(unstarted)
		groups = append(groups, ticketGroup{Kind: groupUnstarted, Tickets: unstarted})
	}

	return groups
}

// sortByStartTime sorts unstarted tickets the same way SortForDisplay does:
// start time ascending, then ID.
func sortByStartTime(tickets []*api.Ticket) {
	sort.SliceStable(tickets, func(i, j int) bool {
		return lessWithinAPIGroup(groupUnstarted, tickets[i], tickets[j])
	})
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

		switch g.Kind {
		case groupNumbered:
			fmt.Fprintf(&b, "%s%d\n", sectionPrefix, g.Priority)
		case groupUnprioritized:
			fmt.Fprintln(&b, unprioritizedHeader)
		case groupUnstarted:
			fmt.Fprintln(&b, unstartedHeader)
		}

		// Blank line after every section header: markdown formatters insert
		// one on save, so emitting it up front avoids diff churn. The parser
		// skips blank lines, so this is round-trip safe.
		b.WriteString("\n")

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

// sectionKind identifies how ticket lines in the current section are
// treated on push.
type sectionKind int

const (
	// sectionClear covers the # Unprioritized section and lines before any
	// header: tickets here get their priority cleared.
	sectionClear sectionKind = iota
	// sectionNumbered covers # Priority N sections: tickets are assigned
	// that priority and a global order.
	sectionNumbered
	// sectionUntouched covers the # Unstarted section: tickets here are
	// left exactly as they are — the section is a display grouping, not an
	// assignment.
	sectionUntouched
)

// ParseReorderPage parses edited reorder-page content with section headers.
// Returns ticket orders (with priority from section and overall order) and
// the IDs of tickets to be cleared: those whose lines were deleted, plus
// those listed under # Unprioritized. Lines under # Unstarted are left
// untouched — no order, no clear — so pushing an unedited page never
// modifies unstarted tickets. The IDs in the result are whatever identifier
// appeared in the content (full UUID or short ID); callers using short IDs
// are responsible for mapping them back to full IDs.
func ParseReorderPage(content string, validIDs map[string]bool) ([]client.TicketOrder, []string, error) {
	lines := strings.Split(strings.TrimRight(content, "\n"), "\n")

	p := &reorderParser{
		seenIDs:      make(map[string]bool),
		untouchedIDs: make(map[string]bool),
	}

	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}

		// Check for section header
		if strings.HasPrefix(line, sectionPrefix) {
			level, err := parsePriorityHeader(line)
			if err != nil {
				continue // skip unrecognized headers
			}

			p.section = sectionNumbered
			p.sectionLevel = level

			continue
		}

		if line == unprioritizedHeader {
			p.section = sectionClear

			continue
		}

		if line == unstartedHeader {
			p.section = sectionUntouched

			continue
		}

		if err := p.ticketLine(line, validIDs); err != nil {
			return nil, nil, err
		}
	}

	return p.orders, collectClearIDs(validIDs, p.seenIDs, p.untouchedIDs, p.orders), nil
}

// reorderParser accumulates state while walking the lines of a reorder page.
type reorderParser struct {
	seenIDs      map[string]bool
	untouchedIDs map[string]bool
	orders       []client.TicketOrder
	section      sectionKind
	sectionLevel int64 // meaningful only when section == sectionNumbered
	orderCounter int64
}

// ticketLine handles a single ticket line according to the current section:
// numbered sections assign priority and order, the unstarted section marks
// the ticket untouched, and clearing sections leave it for collectClearIDs.
// Non-ticket lines are skipped; unknown IDs are an error.
func (p *reorderParser) ticketLine(line string, validIDs map[string]bool) error {
	id, _, found := strings.Cut(line, ":")
	if !found {
		return nil // skip non-ticket lines
	}

	id = strings.TrimSpace(id)
	if !validIDs[id] {
		return fmt.Errorf("%w: %s", ErrUnknownTicketID, id)
	}

	p.orderCounter++
	p.seenIDs[id] = true

	switch p.section {
	case sectionNumbered:
		p.orders = append(p.orders, client.TicketOrder{
			TicketID: id,
			Priority: p.sectionLevel,
			Order:    p.orderCounter,
		})
	case sectionUntouched:
		p.untouchedIDs[id] = true
	case sectionClear:
		// Falls through to clearIDs via collectClearIDs.
	}

	return nil
}

// collectClearIDs returns the IDs whose priority should be cleared: tickets
// in the valid set that were never seen, plus tickets seen only in a
// clearing section (unprioritized or before any header). Tickets in the
// untouched set are never cleared.
func collectClearIDs(validIDs, seenIDs, untouchedIDs map[string]bool, orders []client.TicketOrder) []string {
	clearIDs := findMissingIDs(validIDs, seenIDs)

	orderedSet := make(map[string]bool, len(orders))
	for _, o := range orders {
		orderedSet[o.TicketID] = true
	}

	for id := range seenIDs {
		if !orderedSet[id] && !untouchedIDs[id] {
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
