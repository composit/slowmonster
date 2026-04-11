package tickets

import (
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"

	"git.sr.ht/~mr_mattr/slowmonster/api"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/client"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/ui"
)

var (
	errMissingChild = errors.New("existing child ticket missing from list")
	childShortIDRe = regexp.MustCompile(`^([0-9a-f]{8}): (.+)$`)
)

type childInfo struct {
	id          string
	description string
	order       *float64
}

func parseChildEntries(entries []string, existingChildren []childInfo) ([]childInfo, []string, error) {
	matched := make(map[string]bool, len(existingChildren))

	var existing []childInfo
	var newDescs []string

	for _, entry := range entries {
		m := childShortIDRe.FindStringSubmatch(entry)
		if m == nil {
			newDescs = append(newDescs, entry)
			continue
		}

		prefix := m[1]
		desc := m[2]

		child, err := matchChild(prefix, desc, existingChildren, matched)
		if err != nil {
			return nil, nil, err
		}

		matched[child.id] = true
		existing = append(existing, child)
	}

	for _, c := range existingChildren {
		if !matched[c.id] {
			return nil, nil, fmt.Errorf("%w: %s (%s)", errMissingChild, c.id, c.description)
		}
	}

	return existing, newDescs, nil
}

func matchChild(shortID, desc string, children []childInfo, alreadyMatched map[string]bool) (childInfo, error) {
	var candidates []childInfo

	for _, c := range children {
		if strings.HasSuffix(c.id, shortID) && !alreadyMatched[c.id] {
			candidates = append(candidates, c)
		}
	}

	if len(candidates) == 0 {
		return childInfo{}, fmt.Errorf("no existing child matches short ID %q", shortID)
	}

	if len(candidates) == 1 {
		return candidates[0], nil
	}

	for _, c := range candidates {
		if c.description == desc {
			return c, nil
		}
	}

	return childInfo{}, fmt.Errorf("ambiguous short ID %q with description %q: no exact match", shortID, desc)
}

type orderItem struct {
	id            string
	existingOrder *float64
	newOrder      float64
	changed       bool
}

func calculateOrderValues(items []orderItem) []orderItem {
	if len(items) == 0 {
		return items
	}

	allNil := true
	for _, item := range items {
		if item.existingOrder != nil {
			allNil = false
			break
		}
	}

	if allNil {
		for i := range items {
			items[i].newOrder = float64(i + 1)
			items[i].changed = true
		}
		return items
	}

	inPlace := findInPlaceItems(items)

	for i := range items {
		if inPlace[i] {
			items[i].newOrder = *items[i].existingOrder
			items[i].changed = false
		} else {
			items[i].newOrder = orderBetween(items, i, inPlace)
			items[i].changed = true
		}
	}

	return items
}

type seqEntry struct {
	index int
	order float64
}

func findInPlaceItems(items []orderItem) []bool {
	inPlace := make([]bool, len(items))

	var seq []seqEntry
	for i, item := range items {
		if item.existingOrder != nil {
			seq = append(seq, seqEntry{index: i, order: *item.existingOrder})
		}
	}

	if len(seq) == 0 {
		return inPlace
	}

	lnds := longestNonDecreasingSubseq(seq)
	for _, idx := range lnds {
		inPlace[idx] = true
	}

	return inPlace
}

func longestNonDecreasingSubseq(seq []seqEntry) []int {
	n := len(seq)
	if n == 0 {
		return nil
	}

	dp := make([]int, n)
	prev := make([]int, n)
	for i := range dp {
		dp[i] = 1
		prev[i] = -1
	}

	bestLen := 1
	bestEnd := 0

	for i := 1; i < n; i++ {
		for j := 0; j < i; j++ {
			if seq[j].order <= seq[i].order && dp[j]+1 > dp[i] {
				dp[i] = dp[j] + 1
				prev[i] = j
			}
		}
		if dp[i] >= bestLen {
			bestLen = dp[i]
			bestEnd = i
		}
	}

	result := make([]int, bestLen)
	idx := bestEnd
	for i := bestLen - 1; i >= 0; i-- {
		result[i] = seq[idx].index
		idx = prev[idx]
	}

	return result
}

func orderBetween(items []orderItem, i int, inPlace []bool) float64 {
	var prevOrder, nextOrder *float64

	for j := i - 1; j >= 0; j-- {
		if inPlace[j] || items[j].changed {
			o := items[j].newOrder
			prevOrder = &o
			break
		}
	}

	for j := i + 1; j < len(items); j++ {
		if inPlace[j] {
			o := *items[j].existingOrder
			nextOrder = &o
			break
		}
	}

	switch {
	case prevOrder != nil && nextOrder != nil:
		return (*prevOrder + *nextOrder) / 2
	case prevOrder != nil:
		return *prevOrder + 1.0
	case nextOrder != nil:
		return *nextOrder - 1.0
	default:
		return float64(i + 1)
	}
}

func formatChildEntries(children []childInfo) []string {
	entries := make([]string, len(children))

	for i, c := range children {
		shortID := c.id[len(c.id)-8:]
		entries[i] = fmt.Sprintf("%s: %s", shortID, c.description)
	}

	return entries
}

func apiChildrenToInfo(tickets []*api.Ticket) []childInfo {
	children := make([]childInfo, len(tickets))

	for i, t := range tickets {
		children[i] = childInfo{
			id:          t.GetId(),
			description: t.GetDescription(),
			order:       t.Order,
		}
	}

	sort.Slice(children, func(i, j int) bool {
		oi, oj := children[i].order, children[j].order

		switch {
		case oi != nil && oj != nil:
			return *oi < *oj
		case oi != nil:
			return true
		case oj != nil:
			return false
		default:
			return children[i].id < children[j].id
		}
	})

	return children
}

func buildOrderedItems(entries []string, existingChildren []childInfo) ([]orderItem, map[int]string) {
	matched := make(map[string]bool)
	items := make([]orderItem, 0, len(entries))
	newDescs := make(map[int]string)

	for _, entry := range entries {
		m := childShortIDRe.FindStringSubmatch(entry)
		if m == nil {
			idx := len(items)
			items = append(items, orderItem{id: "", existingOrder: nil})
			newDescs[idx] = entry
			continue
		}

		prefix := m[1]
		desc := m[2]

		child, err := matchChild(prefix, desc, existingChildren, matched)
		if err != nil {
			continue
		}

		matched[child.id] = true
		items = append(items, orderItem{id: child.id, existingOrder: child.order})
	}

	return items, newDescs
}

func hasOrderUpdates(results []orderItem) bool {
	for _, r := range results {
		if r.changed {
			return true
		}
	}

	return false
}

func applyOrderUpdates(c client.TicketClient, results []orderItem, childByID map[string]*api.Ticket) error {
	for _, r := range results {
		if r.id == "" || !r.changed {
			continue
		}

		child, ok := childByID[r.id]
		if !ok {
			continue
		}

		order := r.newOrder
		update := cloneTicketWithOrder(child, &order)

		if err := c.UpdateTicket(update); err != nil {
			return fmt.Errorf("updating order for ticket %s: %w", r.id, err)
		}
	}

	return nil
}

// cloneTicketWithOrder creates a new api.Ticket with all fields copied from
// the source and the Order field replaced with the given value.
func cloneTicketWithOrder(src *api.Ticket, order *float64) *api.Ticket {
	return &api.Ticket{
		Id:          src.Id,
		Description: src.Description,
		Notes:       src.Notes,
		DaysInWeek:  src.DaysInWeek,
		Priority:    src.Priority,
		ParentId:    src.ParentId,
		ClosedAt:    src.ClosedAt,
		StartTime:   src.StartTime,
		DueDate:     src.DueDate,
		Order:       order,
	}
}

func createOrderedChildTickets(c client.TicketClient, u ui.Interactor, parentID string, results []orderItem, newDescs map[int]string) error {
	for i, r := range results {
		desc, isNew := newDescs[i]
		if !isNew {
			continue
		}

		order := r.newOrder

		t := &api.Ticket{
			Description: desc,
			ParentId:    &parentID,
			Order:       &order,
		}

		if err := c.CreateTicket(t); err != nil {
			return fmt.Errorf("creating child ticket %q: %w", desc, err)
		}

		u.Displayf("  Created child ticket: %s\n", desc)
	}

	return nil
}
