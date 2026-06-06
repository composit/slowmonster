package tickets_test

import (
	"errors"
	"testing"
	"time"

	"git.sr.ht/~mr_mattr/slowmonster/internal/tickets"
)

func TestValidateTicket(t *testing.T) { //nolint:funlen // exhaustive table-driven test
	t.Parallel()

	now := time.Date(2025, time.January, 1, 0, 0, 0, 0, time.UTC)
	later := now.Add(24 * time.Hour)

	int64p := func(i int64) *int64 { return &i }
	strp := func(s string) *string { return &s }

	tests := []struct {
		wantErr error
		name    string
		ticket  tickets.Ticket
	}{
		{
			name:    "no recurrence is fine",
			ticket:  tickets.Ticket{Description: "ok"},
			wantErr: nil,
		},
		{
			name: "recurrence count without unit is incomplete",
			ticket: tickets.Ticket{
				Description:     "x",
				RecurrenceCount: int64p(3),
				StartTime:       &now,
			},
			wantErr: tickets.ErrRecurrenceIncomplete,
		},
		{
			name: "recurrence unit without count is incomplete",
			ticket: tickets.Ticket{
				Description:    "x",
				RecurrenceUnit: strp("week"),
				StartTime:      &now,
			},
			wantErr: tickets.ErrRecurrenceIncomplete,
		},
		{
			name: "recurrence count zero is non-positive",
			ticket: tickets.Ticket{
				Description:     "x",
				RecurrenceCount: int64p(0),
				RecurrenceUnit:  strp("day"),
				StartTime:       &now,
			},
			wantErr: tickets.ErrRecurrenceNonPositive,
		},
		{
			name: "recurrence count negative is non-positive",
			ticket: tickets.Ticket{
				Description:     "x",
				RecurrenceCount: int64p(-1),
				RecurrenceUnit:  strp("day"),
				StartTime:       &now,
			},
			wantErr: tickets.ErrRecurrenceNonPositive,
		},
		{
			name: "recurrence unit not in enum",
			ticket: tickets.Ticket{
				Description:     "x",
				RecurrenceCount: int64p(1),
				RecurrenceUnit:  strp("fortnight"),
				StartTime:       &now,
			},
			wantErr: tickets.ErrRecurrenceUnitInvalid,
		},
		{
			name: "recurrence with no anchor",
			ticket: tickets.Ticket{
				Description:     "x",
				RecurrenceCount: int64p(1),
				RecurrenceUnit:  strp("day"),
			},
			wantErr: tickets.ErrRecurrenceNeedsAnchor,
		},
		{
			name: "recurrence with start_time only is fine",
			ticket: tickets.Ticket{
				Description:     "x",
				RecurrenceCount: int64p(1),
				RecurrenceUnit:  strp("day"),
				StartTime:       &now,
				StartTimeAnchor: &now,
			},
			wantErr: nil,
		},
		{
			name: "recurrence with due_date only is fine",
			ticket: tickets.Ticket{
				Description:     "x",
				RecurrenceCount: int64p(1),
				RecurrenceUnit:  strp("day"),
				DueDate:         &now,
				DueDateAnchor:   &now,
			},
			wantErr: nil,
		},
		{
			name: "recurrence with month unit and start_time is fine",
			ticket: tickets.Ticket{
				Description:     "x",
				RecurrenceCount: int64p(1),
				RecurrenceUnit:  strp("month"),
				StartTime:       &now,
				StartTimeAnchor: &now,
			},
			wantErr: nil,
		},
		{
			name: "recurrence with week unit and start_time is fine",
			ticket: tickets.Ticket{
				Description:     "x",
				RecurrenceCount: int64p(2),
				RecurrenceUnit:  strp("week"),
				StartTime:       &now,
				StartTimeAnchor: &now,
			},
			wantErr: nil,
		},
		{
			name: "recurrence with year unit and due_date is fine",
			ticket: tickets.Ticket{
				Description:     "x",
				RecurrenceCount: int64p(1),
				RecurrenceUnit:  strp("year"),
				DueDate:         &now,
				DueDateAnchor:   &now,
			},
			wantErr: nil,
		},
		{
			name: "due_date before start_time fails",
			ticket: tickets.Ticket{
				Description: "x",
				StartTime:   &later,
				DueDate:     &now,
			},
			wantErr: tickets.ErrDueBeforeStart,
		},
		{
			name: "due_date equal to start_time fails (must be strictly after)",
			ticket: tickets.Ticket{
				Description: "x",
				StartTime:   &now,
				DueDate:     &now,
			},
			wantErr: tickets.ErrDueBeforeStart,
		},
		{
			name: "recurrence + start_time without start_time_anchor fails",
			ticket: tickets.Ticket{
				Description:     "x",
				RecurrenceCount: int64p(1),
				RecurrenceUnit:  strp("day"),
				StartTime:       &now,
				// StartTimeAnchor missing — bug
			},
			wantErr: tickets.ErrAnchorMissing,
		},
		{
			name: "recurrence + due_date without due_date_anchor fails",
			ticket: tickets.Ticket{
				Description:     "x",
				RecurrenceCount: int64p(1),
				RecurrenceUnit:  strp("day"),
				DueDate:         &now,
				// DueDateAnchor missing — bug
			},
			wantErr: tickets.ErrAnchorMissing,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			err := tickets.ValidateTicketFields(&tc.ticket)
			if !errors.Is(err, tc.wantErr) {
				t.Errorf("got %v, want %v", err, tc.wantErr)
			}
		})
	}
}
