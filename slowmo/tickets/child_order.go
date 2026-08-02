package tickets

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"

	"google.golang.org/protobuf/proto"

	"git.sr.ht/~mr_mattr/slowmonster/api"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/client"
)

// Errors returned while matching edited child entries against existing children.
var (
	// ErrNoMatchingChild is returned when a short ID matches no existing child.
	ErrNoMatchingChild = errors.New("no existing child matches short ID")
	// ErrAmbiguousShortID is returned when a short ID matches multiple children
	// and the description does not disambiguate them.
	ErrAmbiguousShortID = errors.New("ambiguous short ID")
)

// midpointDivisor halves the gap between two neighboring order values.
const midpointDivisor = 2.0

var childShortIDRe = regexp.MustCompile(`^([0-9a-f]{8}): (.+)$`)

// ChildInfo holds the metadata for a child ticket used in ordering.
type ChildInfo struct {
	Order       *float64
	ID          string
	Description string
}

// OrderItem represents a child ticket's position in an ordered list,
// tracking its existing and computed order values.
type OrderItem struct {
	ExistingOrder *float64
	ID            string
	NewOrder      float64
	Changed       bool
}

func matchChild(shortID, desc string, children []ChildInfo, alreadyMatched map[string]bool) (ChildInfo, error) {
	var candidates []ChildInfo

	for _, c := range children {
		if strings.HasSuffix(c.ID, shortID) && !alreadyMatched[c.ID] {
			candidates = append(candidates, c)
		}
	}

	if len(candidates) == 0 {
		return ChildInfo{}, fmt.Errorf("%w: %q", ErrNoMatchingChild, shortID)
	}

	if len(candidates) == 1 {
		return candidates[0], nil
	}

	for _, c := range candidates {
		if c.Description == desc {
			return c, nil
		}
	}

	return ChildInfo{}, fmt.Errorf("%w: %q with description %q has no exact match", ErrAmbiguousShortID, shortID, desc)
}

// CalculateOrderValues computes optimal order values for a list of items,
// minimizing updates by finding the longest strictly increasing subsequence of
// existing orders that can stay in place.
func CalculateOrderValues(items []OrderItem) []OrderItem {
	if len(items) == 0 {
		return items
	}

	allNil := true

	for _, item := range items {
		if item.ExistingOrder != nil {
			allNil = false

			break
		}
	}

	if allNil {
		for i := range items {
			items[i].NewOrder = float64(i + 1)
			items[i].Changed = true
		}

		return items
	}

	inPlace := findInPlaceItems(items)

	for i := range items {
		if inPlace[i] {
			items[i].NewOrder = *items[i].ExistingOrder
			items[i].Changed = false
		} else {
			items[i].NewOrder = orderBetween(items, i, inPlace)
			items[i].Changed = true
		}
	}

	return items
}

type seqEntry struct {
	index int
	order float64
}

func findInPlaceItems(items []OrderItem) []bool {
	inPlace := make([]bool, len(items))

	var seq []seqEntry

	for i, item := range items {
		if item.ExistingOrder != nil {
			seq = append(seq, seqEntry{index: i, order: *item.ExistingOrder})
		}
	}

	if len(seq) == 0 {
		return inPlace
	}

	lis := longestIncreasingSubseq(seq)
	for _, idx := range lis {
		inPlace[idx] = true
	}

	return inPlace
}

func longestIncreasingSubseq(seq []seqEntry) []int {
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
		for j := range i {
			if seq[j].order < seq[i].order && dp[j]+1 > dp[i] {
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

func orderBetween(items []OrderItem, i int, inPlace []bool) float64 {
	prevOrder := findPrevOrder(items, i, inPlace)
	nextOrder := findNextOrder(items, i, inPlace)

	switch {
	case prevOrder != nil && nextOrder != nil:
		return (*prevOrder + *nextOrder) / midpointDivisor
	case prevOrder != nil:
		return *prevOrder + 1.0
	case nextOrder != nil:
		return *nextOrder - 1.0
	default:
		return float64(i + 1)
	}
}

// findPrevOrder returns the order value of the nearest preceding item that is
// already placed (in place or changed), or nil if there is none.
func findPrevOrder(items []OrderItem, i int, inPlace []bool) *float64 {
	for j := i - 1; j >= 0; j-- {
		if inPlace[j] || items[j].Changed {
			o := items[j].NewOrder

			return &o
		}
	}

	return nil
}

// findNextOrder returns the existing order value of the nearest following item
// that stays in place, or nil if there is none.
func findNextOrder(items []OrderItem, i int, inPlace []bool) *float64 {
	for j := i + 1; j < len(items); j++ {
		if inPlace[j] {
			o := *items[j].ExistingOrder

			return &o
		}
	}

	return nil
}

// FormatChildEntries formats child tickets as "shortID: description" strings.
func FormatChildEntries(children []ChildInfo) []string {
	entries := make([]string, len(children))

	for i, c := range children {
		shortID := c.ID[len(c.ID)-8:]
		entries[i] = fmt.Sprintf("%s: %s", shortID, c.Description)
	}

	return entries
}

// APIChildrenToInfo converts API tickets to ChildInfo structs sorted by order.
func APIChildrenToInfo(tickets []*api.Ticket) []ChildInfo {
	children := make([]ChildInfo, len(tickets))

	for i, t := range tickets {
		children[i] = ChildInfo{
			ID:          t.GetId(),
			Description: t.GetDescription(),
			Order:       t.Order,
		}
	}

	sort.Slice(children, func(i, j int) bool {
		oi, oj := children[i].Order, children[j].Order

		switch {
		case oi != nil && oj != nil:
			return *oi < *oj
		case oi != nil:
			return true
		case oj != nil:
			return false
		default:
			return children[i].ID < children[j].ID
		}
	})

	return children
}

// BuildOrderedItems takes child_tickets entries (either "shortID: description"
// for existing children or plain text for new children) and builds an ordered
// list of items with their existing order values. newDescs maps item indices to
// descriptions for new children that need to be created.
//
//nolint:gocritic // unnamedResult: the two result types are distinct and self-describing; named returns are rejected by nonamedreturns
func BuildOrderedItems(entries []string, existingChildren []ChildInfo) ([]OrderItem, map[int]string) {
	matched := make(map[string]bool)
	items := make([]OrderItem, 0, len(entries))
	newDescs := make(map[int]string)

	for _, entry := range entries {
		m := childShortIDRe.FindStringSubmatch(entry)
		if m == nil {
			idx := len(items)
			items = append(items, OrderItem{ID: "", ExistingOrder: nil})
			newDescs[idx] = entry

			continue
		}

		prefix := m[1]
		desc := m[2]

		child, err := matchChild(prefix, desc, existingChildren, matched)
		if err != nil {
			continue
		}

		matched[child.ID] = true
		items = append(items, OrderItem{ID: child.ID, ExistingOrder: child.Order})
	}

	return items, newDescs
}

// ApplyOrderUpdates sends one combined update per existing child whose order
// or priority changed. priorities maps a child's full ID to its desired
// priority parsed from the parent file's child_tickets entry; a nil value
// clears the priority, and an absent key means the entry carried no opinion
// (leave the server value alone). Passing a nil map applies order changes
// only.
func ApplyOrderUpdates(ctx context.Context, c client.TicketClient, results []OrderItem, childByID map[string]*api.Ticket, priorities map[string]*int64) error {
	for _, r := range results {
		if r.ID == "" {
			continue
		}

		child, ok := childByID[r.ID]
		if !ok {
			continue
		}

		desired, listed := priorities[r.ID]
		priorityChanged := listed && !int64PtrEqual(desired, child.Priority)

		if !r.Changed && !priorityChanged {
			continue
		}

		order := child.Order

		if r.Changed {
			o := r.NewOrder
			order = &o
		}

		update := cloneTicketWithOrder(child, order)
		if priorityChanged {
			update.Priority = desired
		}

		if _, err := c.UpdateTicket(ctx, update); err != nil {
			return fmt.Errorf("updating ticket %s: %w", r.ID, err)
		}
	}

	return nil
}

// int64PtrEqual reports whether two nullable int64s hold the same value.
func int64PtrEqual(a, b *int64) bool {
	if a == nil || b == nil {
		return a == b
	}

	return *a == *b
}

// cloneTicketWithOrder creates a new api.Ticket with all fields copied from
// the source and the Order field replaced with the given value.
func cloneTicketWithOrder(src *api.Ticket, order *float64) *api.Ticket {
	clone := proto.CloneOf(src)
	clone.Order = order

	return clone
}
