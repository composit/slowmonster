package tickets_test

import (
	"sort"
	"testing"

	"git.sr.ht/~mr_mattr/slowmonster/slowmo/tickets"
)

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
