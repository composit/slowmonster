package tickets_test

import (
	"testing"
	"time"

	"git.sr.ht/~mr_mattr/slowmonster/api"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/tickets"
)

func f64Ptr(f float64) *float64 {
	return new(f)
}

func TestSortForDisplay(t *testing.T) {
	t.Parallel()

	now := time.Date(2025, 1, 15, 12, 0, 0, 0, time.UTC)
	yesterday := now.Add(-24 * time.Hour).UnixNano()

	tix := []*api.Ticket{
		{Id: "fff", Description: "No conditions"},
		{Id: "eee", Description: "Priority 3", Priority: int64Ptr(3)},
		{Id: "ddd", Description: "Started", StartTime: &yesterday},
		{Id: "ccc", Description: "Priority 2", Priority: int64Ptr(2)},
		{Id: idAAA, Description: "Priority 1", Priority: int64Ptr(1)},
	}

	tickets.SortForDisplay(tix, now)

	// Expected order:
	// Group 1 (effective priority 1): aaa (priority=1)
	// Group 2 (effective priority 2): ccc (priority=2), ddd (started)
	// Group 3: eee (priority=3)
	// Unprioritized: fff
	expected := []string{idAAA, "ccc", "ddd", "eee", "fff"}

	for i, tt := range tix {
		if tt.GetId() != expected[i] {
			t.Errorf("position %d: got %s, want %s", i, tt.GetId(), expected[i])
		}
	}
}

func TestSortForDisplayOrderWithinGroup(t *testing.T) {
	t.Parallel()

	now := time.Date(2025, 1, 15, 12, 0, 0, 0, time.UTC)

	tix := []*api.Ticket{
		{Id: "ccc", Description: "Third", Priority: int64Ptr(1), Order: f64Ptr(3)},
		{Id: idAAA, Description: "First", Priority: int64Ptr(1), Order: f64Ptr(1)},
		{Id: "bbb", Description: "Second", Priority: int64Ptr(1), Order: f64Ptr(2)},
	}

	tickets.SortForDisplay(tix, now)

	expected := []string{idAAA, "bbb", "ccc"}
	for i, tt := range tix {
		if tt.GetId() != expected[i] {
			t.Errorf("position %d: got %s, want %s", i, tt.GetId(), expected[i])
		}
	}
}

func TestSortForDisplayStartTimePromotesToPriority2(t *testing.T) {
	t.Parallel()

	now := time.Date(2025, 1, 15, 12, 0, 0, 0, time.UTC)
	yesterday := now.Add(-24 * time.Hour).UnixNano()

	// no explicit priority but started -> effective priority 2, before priority 3
	tix := []*api.Ticket{
		{Id: "bbb", Description: "Priority 3", Priority: int64Ptr(3)},
		{Id: idAAA, Description: "Started", StartTime: &yesterday},
	}

	tickets.SortForDisplay(tix, now)

	if tix[0].GetId() != idAAA {
		t.Errorf("expected started ticket to sort first, got %s", tix[0].GetId())
	}
}

func TestSortForDisplayOrderedBeforeUnordered(t *testing.T) {
	t.Parallel()

	now := time.Date(2025, 1, 15, 12, 0, 0, 0, time.UTC)

	tix := []*api.Ticket{
		{Id: "bbb", Description: "No order", Priority: int64Ptr(1)},
		{Id: idAAA, Description: "Has order", Priority: int64Ptr(1), Order: f64Ptr(5)},
	}

	tickets.SortForDisplay(tix, now)

	if tix[0].GetId() != idAAA {
		t.Errorf("expected ordered ticket first, got %s", tix[0].GetId())
	}
}

func TestSortForDisplayEmpty(t *testing.T) {
	t.Parallel()

	tickets.SortForDisplay(nil, time.Now())
	tickets.SortForDisplay([]*api.Ticket{}, time.Now())
}
