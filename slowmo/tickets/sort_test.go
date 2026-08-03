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

	now := time.Date(2026, 8, 3, 12, 0, 0, 0, time.UTC)
	yesterday := now.Add(-24 * time.Hour).UnixNano()
	tomorrow := now.Add(24 * time.Hour).UnixNano()

	tix := []*api.Ticket{
		{Id: "fff", Description: "Unstarted", StartTime: &tomorrow},
		{Id: "eee", Description: "No conditions"},
		{Id: "ddd", Description: "Started, no priority", StartTime: &yesterday},
		{Id: "ccc", Description: "Priority 3", Priority: int64Ptr(3)},
		{Id: "bbb", Description: "Priority 2", Priority: int64Ptr(2)},
		{Id: idAAA, Description: "Priority 1", Priority: int64Ptr(1)},
	}

	tickets.SortForDisplay(tix, now)

	// Numbered groups ascending, then unprioritized (ddd, eee by ID), then
	// unstarted last.
	expected := []string{idAAA, "bbb", "ccc", "ddd", "eee", "fff"}

	for i, tt := range tix {
		if tt.GetId() != expected[i] {
			t.Errorf("position %d: got %s, want %s", i, tt.GetId(), expected[i])
		}
	}
}

func TestSortForDisplayUnstartedSortsLastByStartTime(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 8, 3, 12, 0, 0, 0, time.UTC)
	soon := now.Add(1 * time.Hour).UnixNano()
	later := now.Add(2 * time.Hour).UnixNano()

	// The prioritized-but-unstarted ticket sorts after everything started,
	// and unstarted tickets order by start time (soonest first), not ID.
	tix := []*api.Ticket{
		{Id: idAAA, Description: "Unstarted later", StartTime: &later},
		{Id: "ccc", Description: "Unstarted soon, P1", StartTime: &soon, Priority: int64Ptr(1)},
		{Id: "bbb", Description: "No conditions"},
	}

	tickets.SortForDisplay(tix, now)

	expected := []string{"bbb", "ccc", idAAA}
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
