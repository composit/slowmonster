package tickets_test

import (
	"testing"
	"time"

	"git.sr.ht/~mr_mattr/slowmonster/internal/tickets"
)

func TestEffectivePriority(t *testing.T) { //nolint:funlen // exhaustive table-driven test
	t.Parallel()

	now := time.Date(2026, 5, 5, 12, 0, 0, 0, time.UTC)
	oneWeek := now.Add(7 * 24 * time.Hour)

	soon := now.Add(2 * 24 * time.Hour)
	farFuture := now.Add(30 * 24 * time.Hour)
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
			name:      "due within a week becomes P1",
			ticket:    tickets.Ticket{DueDate: &soon},
			wantLevel: 1,
			wantHas:   true,
		},
		{
			name:      "due far future is not P1 alone",
			ticket:    tickets.Ticket{DueDate: &farFuture},
			wantLevel: 0,
			wantHas:   false,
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

			gotLevel, gotHas := tickets.EffectivePriority(&c.ticket, now, oneWeek)

			if gotLevel != c.wantLevel || gotHas != c.wantHas {
				t.Errorf("EffectivePriority = (%d,%v), want (%d,%v)",
					gotLevel, gotHas, c.wantLevel, c.wantHas)
			}
		})
	}
}
