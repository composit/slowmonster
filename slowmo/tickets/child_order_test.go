package tickets

import (
	"testing"
)

func TestParseChildEntries(t *testing.T) {
	t.Parallel()

	children := []ChildInfo{
		{ID: "019632ab-1234-7000-8000-000000000001", Description: "Fix login bug"},
		{ID: "019632ab-1234-7000-8000-000000000002", Description: "Add caching"},
	}

	entries := []string{
		"00000001: Fix login bug",
		"00000002: Add caching",
		"Write documentation",
	}

	existing, newDescs, err := parseChildEntries(entries, children)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(existing) != 2 {
		t.Fatalf("expected 2 existing, got %d", len(existing))
	}

	if existing[0].ID != children[0].ID {
		t.Errorf("expected first existing id %s, got %s", children[0].ID, existing[0].ID)
	}

	if existing[1].ID != children[1].ID {
		t.Errorf("expected second existing id %s, got %s", children[1].ID, existing[1].ID)
	}

	if len(newDescs) != 1 {
		t.Fatalf("expected 1 new, got %d", len(newDescs))
	}

	if newDescs[0] != "Write documentation" {
		t.Errorf("expected new desc 'Write documentation', got %q", newDescs[0])
	}
}

func TestParseChildEntriesMissingExistingChild(t *testing.T) {
	t.Parallel()

	children := []ChildInfo{
		{ID: "019632ab-1234-7000-8000-000000000001", Description: "Fix login bug"},
		{ID: "019632ab-1234-7000-8000-000000000002", Description: "Add caching"},
	}

	entries := []string{
		"00000001: Fix login bug",
		"Write documentation",
	}

	_, _, err := parseChildEntries(entries, children)
	if err == nil {
		t.Fatal("expected error for missing existing child")
	}
}

func TestParseChildEntriesAmbiguousShortID(t *testing.T) {
	t.Parallel()

	children := []ChildInfo{
		{ID: "019632ab-1234-7000-8000-aabb00000001", Description: "Fix login bug"},
		{ID: "019632ab-5678-7000-8000-ccdd00000001", Description: "Add caching"},
	}

	entries := []string{
		"00000001: Fix login bug",
		"00000001: Add caching",
	}

	existing, _, err := parseChildEntries(entries, children)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if existing[0].ID != children[0].ID {
		t.Errorf("expected first to match %s, got %s", children[0].ID, existing[0].ID)
	}

	if existing[1].ID != children[1].ID {
		t.Errorf("expected second to match %s, got %s", children[1].ID, existing[1].ID)
	}
}

func float64Ptr(f float64) *float64 {
	return &f
}

func TestCalculateOrderValuesFirstTime(t *testing.T) {
	t.Parallel()

	items := []orderItem{
		{id: "a", existingOrder: nil},
		{id: "b", existingOrder: nil},
		{id: "c", existingOrder: nil},
	}

	result := calculateOrderValues(items)

	expected := []float64{1.0, 2.0, 3.0}
	for i, r := range result {
		if r.newOrder != expected[i] {
			t.Errorf("item %d: expected order %f, got %f", i, expected[i], r.newOrder)
		}
	}
}

func TestCalculateOrderValuesNoChange(t *testing.T) {
	t.Parallel()

	items := []orderItem{
		{id: "a", existingOrder: float64Ptr(1.0)},
		{id: "b", existingOrder: float64Ptr(2.0)},
		{id: "c", existingOrder: float64Ptr(3.0)},
	}

	result := calculateOrderValues(items)

	for _, r := range result {
		if r.changed {
			t.Errorf("item %s should not have changed, got new order %f", r.id, r.newOrder)
		}
	}
}

func TestCalculateOrderValuesInsertBetween(t *testing.T) {
	t.Parallel()

	// Move item c between a and b
	items := []orderItem{
		{id: "a", existingOrder: float64Ptr(1.0)},
		{id: "c", existingOrder: float64Ptr(3.0)},
		{id: "b", existingOrder: float64Ptr(2.0)},
	}

	result := calculateOrderValues(items)

	if result[0].changed {
		t.Errorf("item a should not have changed")
	}

	if !result[1].changed || result[1].newOrder != 1.5 {
		t.Errorf("item c: expected changed=true, order=1.5, got changed=%v, order=%f", result[1].changed, result[1].newOrder)
	}

	if result[2].changed {
		t.Errorf("item b should not have changed")
	}
}

func TestCalculateOrderValuesInsertAtStart(t *testing.T) {
	t.Parallel()

	items := []orderItem{
		{id: "c", existingOrder: float64Ptr(3.0)},
		{id: "a", existingOrder: float64Ptr(1.0)},
		{id: "b", existingOrder: float64Ptr(2.0)},
	}

	result := calculateOrderValues(items)

	if !result[0].changed || result[0].newOrder != 0.0 {
		t.Errorf("item c: expected changed=true, order=0.0, got changed=%v, order=%f", result[0].changed, result[0].newOrder)
	}

	if result[1].changed {
		t.Errorf("item a should not have changed")
	}

	if result[2].changed {
		t.Errorf("item b should not have changed")
	}
}

func TestCalculateOrderValuesInsertAtEnd(t *testing.T) {
	t.Parallel()

	items := []orderItem{
		{id: "b", existingOrder: float64Ptr(2.0)},
		{id: "c", existingOrder: float64Ptr(3.0)},
		{id: "a", existingOrder: float64Ptr(1.0)},
	}

	result := calculateOrderValues(items)

	if result[0].changed {
		t.Errorf("item b should not have changed")
	}

	if result[1].changed {
		t.Errorf("item c should not have changed")
	}

	if !result[2].changed || result[2].newOrder != 4.0 {
		t.Errorf("item a: expected changed=true, order=4.0, got changed=%v, order=%f", result[2].changed, result[2].newOrder)
	}
}

func TestCalculateOrderValuesNewItemBetween(t *testing.T) {
	t.Parallel()

	items := []orderItem{
		{id: "a", existingOrder: float64Ptr(1.0)},
		{id: "new", existingOrder: nil},
		{id: "b", existingOrder: float64Ptr(2.0)},
	}

	result := calculateOrderValues(items)

	if result[0].changed {
		t.Errorf("item a should not have changed")
	}

	if !result[1].changed || result[1].newOrder != 1.5 {
		t.Errorf("new item: expected changed=true, order=1.5, got changed=%v, order=%f", result[1].changed, result[1].newOrder)
	}

	if result[2].changed {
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
