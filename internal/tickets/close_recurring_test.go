package tickets_test

import (
	"errors"
	"testing"
	"time"

	"git.sr.ht/~mr_mattr/slowmonster/internal/tickets"
)

func TestCheckNotRecurringOnClose(t *testing.T) {
	t.Parallel()

	now := time.Date(2025, time.January, 1, 0, 0, 0, 0, time.UTC)
	int64p := func(i int64) *int64 { return &i }
	strp := func(s string) *string { return &s }
	timep := func(tm time.Time) *time.Time { return &tm }

	tests := []struct {
		wantErr error
		name    string
		old     tickets.Ticket
		updated tickets.Ticket
	}{
		{
			name:    "open to closed while recurring is refused",
			old:     tickets.Ticket{},
			updated: tickets.Ticket{ClosedAt: timep(now), RecurrenceCount: int64p(1), RecurrenceUnit: strp("week")},
			wantErr: tickets.ErrCannotCloseRecurring,
		},
		{
			name:    "open to closed without recurrence is allowed",
			old:     tickets.Ticket{},
			updated: tickets.Ticket{ClosedAt: timep(now)},
			wantErr: nil,
		},
		{
			name:    "already closed recurring re-save is allowed",
			old:     tickets.Ticket{ClosedAt: timep(now), RecurrenceCount: int64p(1), RecurrenceUnit: strp("week")},
			updated: tickets.Ticket{ClosedAt: timep(now), RecurrenceCount: int64p(1), RecurrenceUnit: strp("week")},
			wantErr: nil,
		},
		{
			name:    "un-closing a recurring ticket is allowed",
			old:     tickets.Ticket{ClosedAt: timep(now), RecurrenceCount: int64p(1), RecurrenceUnit: strp("week")},
			updated: tickets.Ticket{RecurrenceCount: int64p(1), RecurrenceUnit: strp("week")},
			wantErr: nil,
		},
		{
			name:    "no close transition on a recurring ticket is allowed",
			old:     tickets.Ticket{RecurrenceCount: int64p(1), RecurrenceUnit: strp("week")},
			updated: tickets.Ticket{RecurrenceCount: int64p(1), RecurrenceUnit: strp("week")},
			wantErr: nil,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			err := tickets.CheckNotRecurringOnClose(&tc.old, &tc.updated)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("CheckNotRecurringOnClose() = %v, want %v", err, tc.wantErr)
			}
		})
	}
}
