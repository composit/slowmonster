package tickets_test

import (
	"errors"
	"sort"
	"strings"
	"testing"
	"time"

	"git.sr.ht/~mr_mattr/slowmonster/api"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/tickets"
)

// applyUpdatesChildID is the child UUID shared by the TestApplyOrderUpdates*
// group (short ID 22316514).
const applyUpdatesChildID = "019632ab-0000-7000-8000-000022316514"

// errBoom is the static sentinel returned by the failing mock client.
var errBoom = errors.New("boom")

// resolvedOrder returns the IDs of items sorted the way the rest of the codebase
// resolves display order: ascending NewOrder, breaking ties by ascending ID
// (matching SortByOrder / APIChildrenToInfo).
func resolvedOrder(items []tickets.OrderItem) []string {
	sorted := make([]tickets.OrderItem, len(items))
	copy(sorted, items)

	sort.SliceStable(sorted, func(i, j int) bool {
		if sorted[i].NewOrder != sorted[j].NewOrder {
			return sorted[i].NewOrder < sorted[j].NewOrder
		}

		return sorted[i].ID < sorted[j].ID
	})

	ids := make([]string, len(sorted))
	for i, it := range sorted {
		ids[i] = it.ID
	}

	return ids
}

func assertOrder(t *testing.T, got, want []string) {
	t.Helper()

	if len(got) != len(want) {
		t.Fatalf("length mismatch: got %v, want %v", got, want)
	}

	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("resolved order mismatch: got %v, want %v", got, want)
		}
	}
}

// TestCalculateOrderValuesEqualOrders is a regression test for the bug where
// children sharing an equal non-nil order value could not be reordered: the
// longest non-decreasing subsequence treated equal orders as already sorted, so
// every item stayed in place, produced no updates, and the reorder was lost.
func TestCalculateOrderValuesEqualOrders(t *testing.T) {
	t.Parallel()

	// All four children share the same existing order (5.0). The slice order is
	// the user's intended file order, deliberately NOT sorted by ID so the ID
	// tiebreak alone cannot reproduce it.
	items := []tickets.OrderItem{
		{ID: "c", ExistingOrder: new(5.0)},
		{ID: "a", ExistingOrder: new(5.0)},
		{ID: "d", ExistingOrder: new(5.0)},
		{ID: "b", ExistingOrder: new(5.0)},
	}

	result := tickets.CalculateOrderValues(items)

	want := []string{"c", "a", "d", "b"}
	assertOrder(t, resolvedOrder(result), want)
}

// TestCalculateOrderValuesDistinctReorder guards against regression in the
// distinct-order case: a permutation of distinct existing orders must still
// resolve back to the intended file order.
func TestCalculateOrderValuesDistinctReorder(t *testing.T) {
	t.Parallel()

	items := []tickets.OrderItem{
		{ID: "c", ExistingOrder: new(3.0)},
		{ID: "a", ExistingOrder: new(1.0)},
		{ID: "d", ExistingOrder: new(4.0)},
		{ID: "b", ExistingOrder: new(2.0)},
	}

	result := tickets.CalculateOrderValues(items)

	want := []string{"c", "a", "d", "b"}
	assertOrder(t, resolvedOrder(result), want)
}

func TestCalculateOrderValuesFirstTime(t *testing.T) {
	t.Parallel()

	items := []tickets.OrderItem{
		{ID: "a", ExistingOrder: nil},
		{ID: "b", ExistingOrder: nil},
		{ID: "c", ExistingOrder: nil},
	}

	result := tickets.CalculateOrderValues(items)

	expected := []float64{1.0, 2.0, 3.0}
	for i, r := range result {
		if r.NewOrder != expected[i] {
			t.Errorf("item %d: expected order %f, got %f", i, expected[i], r.NewOrder)
		}
	}
}

func TestCalculateOrderValuesNoChange(t *testing.T) {
	t.Parallel()

	items := []tickets.OrderItem{
		{ID: "a", ExistingOrder: new(1.0)},
		{ID: "b", ExistingOrder: new(2.0)},
		{ID: "c", ExistingOrder: new(3.0)},
	}

	result := tickets.CalculateOrderValues(items)

	for _, r := range result {
		if r.Changed {
			t.Errorf("item %s should not have changed, got new order %f", r.ID, r.NewOrder)
		}
	}
}

func TestCalculateOrderValuesInsertBetween(t *testing.T) {
	t.Parallel()

	// Move item c between a and b
	items := []tickets.OrderItem{
		{ID: "a", ExistingOrder: new(1.0)},
		{ID: "c", ExistingOrder: new(3.0)},
		{ID: "b", ExistingOrder: new(2.0)},
	}

	result := tickets.CalculateOrderValues(items)

	if result[0].Changed {
		t.Errorf("item a should not have changed")
	}

	if !result[1].Changed || result[1].NewOrder != 1.5 {
		t.Errorf("item c: expected changed=true, order=1.5, got changed=%v, order=%f", result[1].Changed, result[1].NewOrder)
	}

	if result[2].Changed {
		t.Errorf("item b should not have changed")
	}
}

func TestCalculateOrderValuesInsertAtStart(t *testing.T) {
	t.Parallel()

	items := []tickets.OrderItem{
		{ID: "c", ExistingOrder: new(3.0)},
		{ID: "a", ExistingOrder: new(1.0)},
		{ID: "b", ExistingOrder: new(2.0)},
	}

	result := tickets.CalculateOrderValues(items)

	if !result[0].Changed || result[0].NewOrder != 0.0 {
		t.Errorf("item c: expected changed=true, order=0.0, got changed=%v, order=%f", result[0].Changed, result[0].NewOrder)
	}

	if result[1].Changed {
		t.Errorf("item a should not have changed")
	}

	if result[2].Changed {
		t.Errorf("item b should not have changed")
	}
}

func TestCalculateOrderValuesInsertAtEnd(t *testing.T) {
	t.Parallel()

	items := []tickets.OrderItem{
		{ID: "b", ExistingOrder: new(2.0)},
		{ID: "c", ExistingOrder: new(3.0)},
		{ID: "a", ExistingOrder: new(1.0)},
	}

	result := tickets.CalculateOrderValues(items)

	if result[0].Changed {
		t.Errorf("item b should not have changed")
	}

	if result[1].Changed {
		t.Errorf("item c should not have changed")
	}

	if !result[2].Changed || result[2].NewOrder != 4.0 {
		t.Errorf("item a: expected changed=true, order=4.0, got changed=%v, order=%f", result[2].Changed, result[2].NewOrder)
	}
}

func TestCalculateOrderValuesNewItemBetween(t *testing.T) {
	t.Parallel()

	items := []tickets.OrderItem{
		{ID: "a", ExistingOrder: new(1.0)},
		{ID: "new", ExistingOrder: nil},
		{ID: "b", ExistingOrder: new(2.0)},
	}

	result := tickets.CalculateOrderValues(items)

	if result[0].Changed {
		t.Errorf("item a should not have changed")
	}

	if !result[1].Changed || result[1].NewOrder != 1.5 {
		t.Errorf("new item: expected changed=true, order=1.5, got changed=%v, order=%f", result[1].Changed, result[1].NewOrder)
	}

	if result[2].Changed {
		t.Errorf("item b should not have changed")
	}
}

func TestFormatChildEntries(t *testing.T) {
	t.Parallel()

	children := []tickets.ChildInfo{
		{ID: "019632ab-1234-7000-8000-000000000001", Description: "Fix login bug", Order: new(1.0)},
		{ID: "019632ab-5678-7000-8000-000000000002", Description: "Add caching", Order: new(2.0)},
	}

	entries := tickets.FormatChildEntries(children)

	if len(entries) != 2 {
		t.Fatalf("expected 2 entries, got %d", len(entries))
	}

	if entries[0] != "00000001: Fix login bug" {
		t.Errorf("expected '00000001: Fix login bug', got %q", entries[0])
	}

	if entries[1] != "00000002: Add caching" {
		t.Errorf("expected '00000002: Add caching', got %q", entries[1])
	}
}

func TestApplyOrderUpdatesPreservesAllTicketFields(t *testing.T) {
	t.Parallel()

	completed := time.Date(2026, 7, 1, 12, 0, 0, 0, time.UTC).UnixNano()
	count := int64(1)
	unit := "day"

	child := &api.Ticket{
		Id:              "00000000-0000-0000-0000-0000bbbbbbbb",
		Description:     "Child",
		Notes:           "keep me",
		CompletedAt:     &completed,
		RecurrenceCount: &count,
		RecurrenceUnit:  &unit,
	}

	c := &TestTicketClient{}
	childByID := map[string]*api.Ticket{child.GetId(): child}
	results := []tickets.OrderItem{
		{
			ID:       child.GetId(),
			NewOrder: 2.0,
			Changed:  true,
		},
	}

	if err := tickets.ApplyOrderUpdates(t.Context(), c, results, childByID, nil); err != nil {
		t.Fatalf("ApplyOrderUpdates: %v", err)
	}

	if len(c.UpdatedTickets) != 1 {
		t.Fatalf("expected 1 update, got %d", len(c.UpdatedTickets))
	}

	got := c.UpdatedTickets[0]

	if got.Order == nil || got.GetOrder() != 2.0 {
		t.Errorf("Order = %v, want 2.0", got.Order)
	}

	if got.CompletedAt == nil || got.GetCompletedAt() != completed {
		t.Errorf("CompletedAt was not preserved: %v", got.CompletedAt)
	}

	if got.GetRecurrenceCount() != count || got.GetRecurrenceUnit() != unit {
		t.Errorf("recurrence was not preserved: %v %v", got.RecurrenceCount, got.RecurrenceUnit)
	}

	if got.GetNotes() != "keep me" {
		t.Errorf("Notes = %q, want %q", got.GetNotes(), "keep me")
	}
}

func TestApplyOrderUpdatesPriorityOnlyChange(t *testing.T) {
	t.Parallel()

	childID := applyUpdatesChildID
	order := float64(1)
	oldPriority := int64(3)
	newPriority := int64(1)

	child := &api.Ticket{Id: childID, Description: "child", Order: &order, Priority: &oldPriority}
	c := &TestTicketClient{}

	// Order unchanged (Changed: false); only the priority differs.
	results := []tickets.OrderItem{
		{ID: childID, ExistingOrder: &order, NewOrder: order, Changed: false},
	}
	priorities := map[string]*int64{childID: &newPriority}

	err := tickets.ApplyOrderUpdates(t.Context(), c, results, map[string]*api.Ticket{childID: child}, priorities)
	if err != nil {
		t.Fatalf("ApplyOrderUpdates: %v", err)
	}

	if len(c.UpdatedTickets) != 1 {
		t.Fatalf("got %d updates, want 1", len(c.UpdatedTickets))
	}

	got := c.UpdatedTickets[0]

	if got.Priority == nil || got.GetPriority() != newPriority {
		t.Errorf("Priority: got %v, want %d", got.Priority, newPriority)
	}

	if got.Order == nil || got.GetOrder() != order {
		t.Errorf("Order must be preserved on a priority-only change: got %v, want %g", got.Order, order)
	}
}

func TestApplyOrderUpdatesClearsPriority(t *testing.T) {
	t.Parallel()

	childID := applyUpdatesChildID
	order := float64(1)
	oldPriority := int64(3)

	child := &api.Ticket{Id: childID, Description: "child", Order: &order, Priority: &oldPriority}
	c := &TestTicketClient{}

	results := []tickets.OrderItem{
		{ID: childID, ExistingOrder: &order, NewOrder: order, Changed: false},
	}

	// Present in the map with a nil value = the entry's p<N> segment was
	// deleted = clear the priority.
	priorities := map[string]*int64{childID: nil}

	err := tickets.ApplyOrderUpdates(t.Context(), c, results, map[string]*api.Ticket{childID: child}, priorities)
	if err != nil {
		t.Fatalf("ApplyOrderUpdates: %v", err)
	}

	if len(c.UpdatedTickets) != 1 {
		t.Fatalf("got %d updates, want 1", len(c.UpdatedTickets))
	}

	if got := c.UpdatedTickets[0]; got.Priority != nil {
		t.Errorf("Priority: got %d, want nil (cleared)", got.GetPriority())
	}
}

func TestApplyOrderUpdatesNoRPCWhenNothingChanged(t *testing.T) {
	t.Parallel()

	childID := applyUpdatesChildID
	order := float64(1)
	priority := int64(3)
	samePriority := int64(3)

	child := &api.Ticket{Id: childID, Description: "child", Order: &order, Priority: &priority}
	c := &TestTicketClient{}

	results := []tickets.OrderItem{
		{ID: childID, ExistingOrder: &order, NewOrder: order, Changed: false},
	}
	priorities := map[string]*int64{childID: &samePriority}

	err := tickets.ApplyOrderUpdates(t.Context(), c, results, map[string]*api.Ticket{childID: child}, priorities)
	if err != nil {
		t.Fatalf("ApplyOrderUpdates: %v", err)
	}

	if len(c.UpdatedTickets) != 0 {
		t.Errorf("got %d updates, want 0 (order and priority both unchanged)", len(c.UpdatedTickets))
	}
}

func TestApplyOrderUpdatesCombinesOrderAndPriorityInOneRPC(t *testing.T) {
	t.Parallel()

	childID := applyUpdatesChildID
	oldOrder := float64(5)
	newPriority := int64(1)

	child := &api.Ticket{Id: childID, Description: "child", Order: &oldOrder}
	c := &TestTicketClient{}

	results := []tickets.OrderItem{
		{ID: childID, ExistingOrder: &oldOrder, NewOrder: 1, Changed: true},
	}
	priorities := map[string]*int64{childID: &newPriority}

	err := tickets.ApplyOrderUpdates(t.Context(), c, results, map[string]*api.Ticket{childID: child}, priorities)
	if err != nil {
		t.Fatalf("ApplyOrderUpdates: %v", err)
	}

	if len(c.UpdatedTickets) != 1 {
		t.Fatalf("got %d updates, want exactly 1 combined update", len(c.UpdatedTickets))
	}

	got := c.UpdatedTickets[0]

	if got.Order == nil || got.GetOrder() != 1 {
		t.Errorf("Order: got %v, want 1", got.Order)
	}

	if got.Priority == nil || got.GetPriority() != newPriority {
		t.Errorf("Priority: got %v, want %d", got.Priority, newPriority)
	}
}

func TestApplyOrderUpdatesUnlistedChildPriorityUntouched(t *testing.T) {
	t.Parallel()

	childID := applyUpdatesChildID
	oldOrder := float64(5)
	priority := int64(3)

	child := &api.Ticket{Id: childID, Description: "child", Order: &oldOrder, Priority: &priority}
	c := &TestTicketClient{}

	// Order changes but the child has no entry in the priorities map (e.g.
	// its whole line was deleted, or the caller passed nil): priority must
	// ride through unchanged.
	results := []tickets.OrderItem{
		{ID: childID, ExistingOrder: &oldOrder, NewOrder: 1, Changed: true},
	}

	err := tickets.ApplyOrderUpdates(t.Context(), c, results, map[string]*api.Ticket{childID: child}, nil)
	if err != nil {
		t.Fatalf("ApplyOrderUpdates: %v", err)
	}

	if len(c.UpdatedTickets) != 1 {
		t.Fatalf("got %d updates, want 1", len(c.UpdatedTickets))
	}

	if got := c.UpdatedTickets[0]; got.Priority == nil || got.GetPriority() != priority {
		t.Errorf("Priority must be untouched for unlisted children: got %v, want %d", got.Priority, priority)
	}
}

func TestApplyOrderUpdatesSetsPriorityFromNil(t *testing.T) {
	t.Parallel()

	childID := applyUpdatesChildID
	order := float64(1)
	newPriority := int64(2)

	// Child has no priority on the server; the entry now carries p2.
	child := &api.Ticket{Id: childID, Description: "child", Order: &order}
	c := &TestTicketClient{}

	results := []tickets.OrderItem{
		{ID: childID, ExistingOrder: &order, NewOrder: order, Changed: false},
	}
	priorities := map[string]*int64{childID: &newPriority}

	err := tickets.ApplyOrderUpdates(t.Context(), c, results, map[string]*api.Ticket{childID: child}, priorities)
	if err != nil {
		t.Fatalf("ApplyOrderUpdates: %v", err)
	}

	if len(c.UpdatedTickets) != 1 {
		t.Fatalf("got %d updates, want 1", len(c.UpdatedTickets))
	}

	got := c.UpdatedTickets[0]

	if got.Priority == nil || got.GetPriority() != newPriority {
		t.Errorf("Priority: got %v, want %d", got.Priority, newPriority)
	}

	if got.Order == nil || got.GetOrder() != order {
		t.Errorf("Order must be preserved when setting a priority: got %v, want %g", got.Order, order)
	}
}

func TestApplyOrderUpdatesReturnsUpdateError(t *testing.T) {
	t.Parallel()

	childID := applyUpdatesChildID
	oldOrder := float64(5)
	sentinel := errBoom

	child := &api.Ticket{Id: childID, Description: "child", Order: &oldOrder}
	c := &TestTicketClient{Error: sentinel}

	results := []tickets.OrderItem{
		{ID: childID, ExistingOrder: &oldOrder, NewOrder: 1, Changed: true},
	}

	err := tickets.ApplyOrderUpdates(t.Context(), c, results, map[string]*api.Ticket{childID: child}, nil)
	if err == nil {
		t.Fatal("ApplyOrderUpdates: got nil error, want wrapped UpdateTicket error")
	}

	if !errors.Is(err, sentinel) {
		t.Errorf("errors.Is: error %v does not wrap sentinel %v", err, sentinel)
	}

	if !strings.Contains(err.Error(), "updating ticket") {
		t.Errorf("error message %q does not contain %q", err.Error(), "updating ticket")
	}
}
