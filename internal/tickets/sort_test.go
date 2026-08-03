package tickets_test

import (
	"testing"
	"time"

	"github.com/google/uuid"

	"git.sr.ht/~mr_mattr/slowmonster/internal/tickets"
)

func TestGroup(t *testing.T) { //nolint:funlen // exhaustive table-driven test
	t.Parallel()

	now := time.Date(2026, 8, 3, 12, 0, 0, 0, time.UTC)

	past := now.Add(-1 * time.Hour)
	future := now.Add(1 * time.Hour)

	int64p := func(n int64) *int64 { return &n }

	cases := []struct {
		name   string
		ticket tickets.Ticket
		want   tickets.DisplayGroup
	}{
		{
			name:   "future start_time is unstarted",
			ticket: tickets.Ticket{StartTime: &future},
			want:   tickets.DisplayGroup{Kind: tickets.GroupUnstarted},
		},
		{
			name:   "future start_time with explicit priority is still unstarted",
			ticket: tickets.Ticket{StartTime: &future, Priority: int64p(3)},
			want:   tickets.DisplayGroup{Kind: tickets.GroupUnstarted},
		},
		{
			name:   "past start_time without priority is unprioritized",
			ticket: tickets.Ticket{StartTime: &past},
			want:   tickets.DisplayGroup{Kind: tickets.GroupUnprioritized},
		},
		{
			name:   "start_time equal to now counts as started",
			ticket: tickets.Ticket{StartTime: &now, Priority: int64p(2)},
			want:   tickets.DisplayGroup{Kind: tickets.GroupNumbered, Level: 2},
		},
		{
			name:   "past start_time with priority uses the priority",
			ticket: tickets.Ticket{StartTime: &past, Priority: int64p(5)},
			want:   tickets.DisplayGroup{Kind: tickets.GroupNumbered, Level: 5},
		},
		{
			name:   "explicit P1",
			ticket: tickets.Ticket{Priority: int64p(1)},
			want:   tickets.DisplayGroup{Kind: tickets.GroupNumbered, Level: 1},
		},
		{
			name:   "no signals is unprioritized",
			ticket: tickets.Ticket{},
			want:   tickets.DisplayGroup{Kind: tickets.GroupUnprioritized},
		},
		{
			name:   "non-positive priority is unprioritized",
			ticket: tickets.Ticket{Priority: int64p(0)},
			want:   tickets.DisplayGroup{Kind: tickets.GroupUnprioritized},
		},
		{
			name:   "negative priority is unprioritized",
			ticket: tickets.Ticket{Priority: int64p(-1)},
			want:   tickets.DisplayGroup{Kind: tickets.GroupUnprioritized},
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()

			got := tickets.Group(&c.ticket, now)

			if got != c.want {
				t.Errorf("Group = %+v, want %+v", got, c.want)
			}
		})
	}
}

func TestSortForDisplayGroupOrder(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 8, 3, 12, 0, 0, 0, time.UTC)

	past := now.Add(-1 * time.Hour)
	soon := now.Add(1 * time.Hour)
	later := now.Add(2 * time.Hour)

	int64p := func(n int64) *int64 { return &n }

	id := func(b byte) uuid.UUID {
		var u uuid.UUID

		u[0] = b

		return u
	}

	tix := []tickets.Ticket{
		{ID: id(6), StartTime: &later},                     // unstarted, later
		{ID: id(4), StartTime: &past},                      // started, no priority -> unprioritized
		{ID: id(5), StartTime: &soon, Priority: int64p(1)}, // unstarted despite P1, sooner
		{ID: id(2), Priority: int64p(3)},                   // P3
		{ID: id(3)},                                        // unprioritized
		{ID: id(1), Priority: int64p(1), StartTime: &past}, // started P1
	}

	tickets.SortForDisplay(tix, now)

	// P1, P3, unprioritized (by ID), unstarted (by start_time asc).
	wantOrder := []byte{1, 2, 3, 4, 5, 6}

	for i, want := range wantOrder {
		if tix[i].ID[0] != want {
			t.Errorf("position %d: got id starting %d, want %d", i, tix[i].ID[0], want)
		}
	}
}

func TestSortForDisplayOrderTiebreakWithinGroup(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 8, 3, 12, 0, 0, 0, time.UTC)

	int64p := func(n int64) *int64 { return &n }
	float64p := func(f float64) *float64 { return &f }

	id := func(b byte) uuid.UUID {
		var u uuid.UUID

		u[0] = b

		return u
	}

	// Same numbered level: order ascending, nil order last.
	tix := []tickets.Ticket{
		{ID: id(3), Priority: int64p(2)},                     // nil order sorts last
		{ID: id(2), Priority: int64p(2), Order: float64p(5)}, // higher order
		{ID: id(1), Priority: int64p(2), Order: float64p(1)}, // lowest order first
	}

	tickets.SortForDisplay(tix, now)

	wantOrder := []byte{1, 2, 3}

	for i, want := range wantOrder {
		if tix[i].ID[0] != want {
			t.Errorf("position %d: got id starting %d, want %d", i, tix[i].ID[0], want)
		}
	}
}
