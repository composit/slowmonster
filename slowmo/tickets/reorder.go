package tickets

import (
	"errors"
	"fmt"
	"sort"
	"strings"

	"git.sr.ht/~mr_mattr/slowmonster/api"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/client"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/ui"
)

// ErrUnknownTicketID is returned when an edited line contains a ticket ID not in the open set.
var ErrUnknownTicketID = errors.New("unrecognized ticket ID")

// ReorderTickets fetches open tickets, opens them in the user's editor for reordering,
// then calls the ReorderTickets RPC with the new ordering.
func ReorderTickets(c client.TicketClient, u ui.Interactor) error {
	allTickets, err := c.GetTickets()
	if err != nil {
		return fmt.Errorf("fetching tickets: %w", err)
	}

	openTickets := filterOpen(allTickets)
	if len(openTickets) == 0 {
		u.Displayln("No open tickets to reorder.")
		return nil
	}

	sortTickets(openTickets)
	content := formatTicketList(openTickets)

	edited, err := u.Edit([]byte(content), ".txt")
	if err != nil {
		return fmt.Errorf("editing ticket list: %w", err)
	}

	if string(edited) == content {
		u.Displayln("No changes made.")
		return nil
	}

	openIDs := buildIDSet(openTickets)

	orderedIDs, err := parseEditedLines(string(edited), openIDs)
	if err != nil {
		return err
	}

	clearIDs := findClearedIDs(openIDs, orderedIDs)

	if err := c.ReorderTickets(orderedIDs, clearIDs); err != nil {
		return fmt.Errorf("reordering tickets: %w", err)
	}

	u.Displayf("Reordered %d tickets.\n", len(orderedIDs))

	return nil
}

func filterOpen(tickets []*api.Ticket) []*api.Ticket {
	open := make([]*api.Ticket, 0, len(tickets))

	for _, t := range tickets {
		if t.ClosedAt == nil {
			open = append(open, t)
		}
	}

	return open
}

// sortTickets sorts tickets: prioritized first (ascending), then unprioritized, with ID as tiebreaker.
func sortTickets(tickets []*api.Ticket) {
	sort.Slice(tickets, func(i, j int) bool {
		pi := tickets[i].Priority
		pj := tickets[j].Priority

		switch {
		case pi != nil && pj != nil:
			if *pi != *pj {
				return *pi < *pj
			}

			return tickets[i].GetId() < tickets[j].GetId()
		case pi != nil:
			return true
		case pj != nil:
			return false
		default:
			return tickets[i].GetId() < tickets[j].GetId()
		}
	})
}

func formatTicketList(tickets []*api.Ticket) string {
	var b strings.Builder

	for _, t := range tickets {
		fmt.Fprintf(&b, "%s: %s\n", t.GetId(), t.GetDescription())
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

func parseEditedLines(content string, validIDs map[string]bool) ([]string, error) {
	lines := strings.Split(strings.TrimRight(content, "\n"), "\n")
	orderedIDs := make([]string, 0, len(lines))

	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}

		id, _, found := strings.Cut(line, ":")
		if !found {
			return nil, fmt.Errorf("%w: %q", ErrUnknownTicketID, line)
		}

		id = strings.TrimSpace(id)
		if !validIDs[id] {
			return nil, fmt.Errorf("%w: %s", ErrUnknownTicketID, id)
		}

		orderedIDs = append(orderedIDs, id)
	}

	return orderedIDs, nil
}

func findClearedIDs(allIDs map[string]bool, orderedIDs []string) []string {
	present := make(map[string]bool, len(orderedIDs))

	for _, id := range orderedIDs {
		present[id] = true
	}

	cleared := make([]string, 0)

	for id := range allIDs {
		if !present[id] {
			cleared = append(cleared, id)
		}
	}

	return cleared
}
