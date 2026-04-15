package tickets

import (
	"testing"
)

func float64Ptr(f float64) *float64 {
	return &f
}

func TestCalculateOrderValuesFirstTime(t *testing.T) {
	t.Parallel()

	items := []OrderItem{
		{ID: "a", ExistingOrder: nil},
		{ID: "b", ExistingOrder: nil},
		{ID: "c", ExistingOrder: nil},
	}

	result := CalculateOrderValues(items)

	expected := []float64{1.0, 2.0, 3.0}
	for i, r := range result {
		if r.NewOrder != expected[i] {
			t.Errorf("item %d: expected order %f, got %f", i, expected[i], r.NewOrder)
		}
	}
}

func TestCalculateOrderValuesNoChange(t *testing.T) {
	t.Parallel()

	items := []OrderItem{
		{ID: "a", ExistingOrder: float64Ptr(1.0)},
		{ID: "b", ExistingOrder: float64Ptr(2.0)},
		{ID: "c", ExistingOrder: float64Ptr(3.0)},
	}

	result := CalculateOrderValues(items)

	for _, r := range result {
		if r.Changed {
			t.Errorf("item %s should not have changed, got new order %f", r.ID, r.NewOrder)
		}
	}
}

func TestCalculateOrderValuesInsertBetween(t *testing.T) {
	t.Parallel()

	// Move item c between a and b
	items := []OrderItem{
		{ID: "a", ExistingOrder: float64Ptr(1.0)},
		{ID: "c", ExistingOrder: float64Ptr(3.0)},
		{ID: "b", ExistingOrder: float64Ptr(2.0)},
	}

	result := CalculateOrderValues(items)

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

	items := []OrderItem{
		{ID: "c", ExistingOrder: float64Ptr(3.0)},
		{ID: "a", ExistingOrder: float64Ptr(1.0)},
		{ID: "b", ExistingOrder: float64Ptr(2.0)},
	}

	result := CalculateOrderValues(items)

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

	items := []OrderItem{
		{ID: "b", ExistingOrder: float64Ptr(2.0)},
		{ID: "c", ExistingOrder: float64Ptr(3.0)},
		{ID: "a", ExistingOrder: float64Ptr(1.0)},
	}

	result := CalculateOrderValues(items)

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

	items := []OrderItem{
		{ID: "a", ExistingOrder: float64Ptr(1.0)},
		{ID: "new", ExistingOrder: nil},
		{ID: "b", ExistingOrder: float64Ptr(2.0)},
	}

	result := CalculateOrderValues(items)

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

	children := []ChildInfo{
		{ID: "019632ab-1234-7000-8000-000000000001", Description: "Fix login bug", Order: float64Ptr(1.0)},
		{ID: "019632ab-5678-7000-8000-000000000002", Description: "Add caching", Order: float64Ptr(2.0)},
	}

	entries := FormatChildEntries(children)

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
