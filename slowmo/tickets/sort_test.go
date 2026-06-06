package tickets_test

import (
	"testing"
	"time"

	"git.sr.ht/~mr_mattr/slowmonster/api"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/tickets"
)

//go:fix inline
func f64Ptr(f float64) *float64 {
	return new(f)
}

func TestSortForDisplay(t *testing.T) {
	t.Parallel()

	now := time.Date(2025, 1, 15, 12, 0, 0, 0, time.UTC)
	threeDays := now.Add(3 * 24 * time.Hour).UnixNano()
	yesterday := now.Add(-24 * time.Hour).UnixNano()
	twoWeeks := now.Add(14 * 24 * time.Hour).UnixNano()

	tix := []*api.Ticket{
		{Id: "fff", Description: "No conditions"},
		{Id: "ggg", Description: "Due far", DueDate: &twoWeeks},
		{Id: "eee", Description: "Priority 3", Priority: int64Ptr(3)},
		{Id: "ddd", Description: "Started", StartTime: &yesterday},
		{Id: "ccc", Description: "Priority 2", Priority: int64Ptr(2)},
		{Id: "bbb", Description: "Due soon", DueDate: &threeDays},
		{Id: "aaa", Description: "Priority 1", Priority: int64Ptr(1)},
	}

	tickets.SortForDisplay(tix, now)

	// Expected order:
	// Group 1 (effective priority 1): aaa (priority=1), bbb (due soon)
	// Group 2 (effective priority 2): ccc (priority=2), ddd (started)
	// Group 3: eee (priority=3)
	// Unprioritized: fff, ggg (sorted by ID)
	expected := []string{"aaa", "bbb", "ccc", "ddd", "eee", "fff", "ggg"}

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
		{Id: "aaa", Description: "First", Priority: int64Ptr(1), Order: f64Ptr(1)},
		{Id: "bbb", Description: "Second", Priority: int64Ptr(1), Order: f64Ptr(2)},
	}

	tickets.SortForDisplay(tix, now)

	expected := []string{"aaa", "bbb", "ccc"}
	for i, tt := range tix {
		if tt.GetId() != expected[i] {
			t.Errorf("position %d: got %s, want %s", i, tt.GetId(), expected[i])
		}
	}
}

func TestSortForDisplayDueDateOverridesPriority(t *testing.T) {
	t.Parallel()

	now := time.Date(2025, 1, 15, 12, 0, 0, 0, time.UTC)
	threeDays := now.Add(3 * 24 * time.Hour).UnixNano()

	// priority=5 but due soon -> effective priority 1, should sort before priority=2
	tix := []*api.Ticket{
		{Id: "bbb", Description: "Priority 2", Priority: int64Ptr(2)},
		{Id: "aaa", Description: "P5 due soon", Priority: int64Ptr(5), DueDate: &threeDays},
	}

	tickets.SortForDisplay(tix, now)

	if tix[0].GetId() != "aaa" {
		t.Errorf("expected P5 with due date to sort first, got %s", tix[0].GetId())
	}
}

func TestSortForDisplayStartTimePromotesToPriority2(t *testing.T) {
	t.Parallel()

	now := time.Date(2025, 1, 15, 12, 0, 0, 0, time.UTC)
	yesterday := now.Add(-24 * time.Hour).UnixNano()

	// no explicit priority but started -> effective priority 2, before priority 3
	tix := []*api.Ticket{
		{Id: "bbb", Description: "Priority 3", Priority: int64Ptr(3)},
		{Id: "aaa", Description: "Started", StartTime: &yesterday},
	}

	tickets.SortForDisplay(tix, now)

	if tix[0].GetId() != "aaa" {
		t.Errorf("expected started ticket to sort first, got %s", tix[0].GetId())
	}
}

func TestSortForDisplayOrderedBeforeUnordered(t *testing.T) {
	t.Parallel()

	now := time.Date(2025, 1, 15, 12, 0, 0, 0, time.UTC)

	tix := []*api.Ticket{
		{Id: "bbb", Description: "No order", Priority: int64Ptr(1)},
		{Id: "aaa", Description: "Has order", Priority: int64Ptr(1), Order: f64Ptr(5)},
	}

	tickets.SortForDisplay(tix, now)

	if tix[0].GetId() != "aaa" {
		t.Errorf("expected ordered ticket first, got %s", tix[0].GetId())
	}
}

func TestSortForDisplayEmpty(t *testing.T) {
	t.Parallel()

	tickets.SortForDisplay(nil, time.Now())
	tickets.SortForDisplay([]*api.Ticket{}, time.Now())
}
