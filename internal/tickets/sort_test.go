package tickets_test

import (
	"testing"
	"time"

	"git.sr.ht/~mr_mattr/slowmonster/internal/tickets"
)

func TestEffectivePriority(t *testing.T) { //nolint:funlen // exhaustive table-driven test
	t.Parallel()

	now := time.Date(2026, 5, 5, 12, 0, 0, 0, time.UTC)

	past := now.Add(-1 * time.Hour)
	future := now.Add(1 * time.Hour)

	int64p := func(n int64) *int64 { return &n }

	cases := []struct {
		name      string
		ticket    tickets.Ticket
		wantLevel int64
		wantHas   bool
	}{
		{
			name:      "explicit P1",
			ticket:    tickets.Ticket{Priority: int64p(1)},
			wantLevel: 1,
			wantHas:   true,
		},
		{
			name:      "explicit P2",
			ticket:    tickets.Ticket{Priority: int64p(2)},
			wantLevel: 2,
			wantHas:   true,
		},
		{
			name:      "start_time in the past becomes P2",
			ticket:    tickets.Ticket{StartTime: &past},
			wantLevel: 2,
			wantHas:   true,
		},
		{
			name:      "start_time in the future does not promote",
			ticket:    tickets.Ticket{StartTime: &future},
			wantLevel: 0,
			wantHas:   false,
		},
		{
			name:      "explicit P3",
			ticket:    tickets.Ticket{Priority: int64p(3)},
			wantLevel: 3,
			wantHas:   true,
		},
		{
			name:      "explicit P5",
			ticket:    tickets.Ticket{Priority: int64p(5)},
			wantLevel: 5,
			wantHas:   true,
		},
		{
			name:      "no priority signals returns hasPriority=false",
			ticket:    tickets.Ticket{},
			wantLevel: 0,
			wantHas:   false,
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()

			gotLevel, gotHas := tickets.EffectivePriority(&c.ticket, now)

			if gotLevel != c.wantLevel || gotHas != c.wantHas {
				t.Errorf("EffectivePriority = (%d,%v), want (%d,%v)",
					gotLevel, gotHas, c.wantLevel, c.wantHas)
			}
		})
	}
}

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
