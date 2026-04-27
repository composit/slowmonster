package tickets

import (
	"errors"
	"testing"
	"time"
)

func TestValidateTicket(t *testing.T) {
	t.Parallel()

	now := time.Date(2025, time.January, 1, 0, 0, 0, 0, time.UTC)
	later := now.Add(24 * time.Hour)

	int64p := func(i int64) *int64 { return &i }
	strp := func(s string) *string { return &s }

	tests := []struct {
		name    string
		ticket  Ticket
		wantErr error
	}{
		{
			name:    "no recurrence is fine",
			ticket:  Ticket{Description: "ok"},
			wantErr: nil,
		},
		{
			name: "recurrence count without unit is incomplete",
			ticket: Ticket{
				Description:     "x",
				RecurrenceCount: int64p(3),
				StartTime:       &now,
			},
			wantErr: ErrRecurrenceIncomplete,
		},
		{
			name: "recurrence unit without count is incomplete",
			ticket: Ticket{
				Description:    "x",
				RecurrenceUnit: strp("week"),
				StartTime:      &now,
			},
			wantErr: ErrRecurrenceIncomplete,
		},
		{
			name: "recurrence count zero is non-positive",
			ticket: Ticket{
				Description:     "x",
				RecurrenceCount: int64p(0),
				RecurrenceUnit:  strp("day"),
				StartTime:       &now,
			},
			wantErr: ErrRecurrenceNonPositive,
		},
		{
			name: "recurrence count negative is non-positive",
			ticket: Ticket{
				Description:     "x",
				RecurrenceCount: int64p(-1),
				RecurrenceUnit:  strp("day"),
				StartTime:       &now,
			},
			wantErr: ErrRecurrenceNonPositive,
		},
		{
			name: "recurrence unit not in enum",
			ticket: Ticket{
				Description:     "x",
				RecurrenceCount: int64p(1),
				RecurrenceUnit:  strp("fortnight"),
				StartTime:       &now,
			},
			wantErr: ErrRecurrenceUnitInvalid,
		},
		{
			name: "recurrence with no anchor",
			ticket: Ticket{
				Description:     "x",
				RecurrenceCount: int64p(1),
				RecurrenceUnit:  strp("day"),
			},
			wantErr: ErrRecurrenceNeedsAnchor,
		},
		{
			name: "recurrence with start_time only is fine",
			ticket: Ticket{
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
			ticket: Ticket{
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
			ticket: Ticket{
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
			ticket: Ticket{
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
			ticket: Ticket{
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
			ticket: Ticket{
				Description: "x",
				StartTime:   &later,
				DueDate:     &now,
			},
			wantErr: ErrDueBeforeStart,
		},
		{
			name: "due_date equal to start_time fails (must be strictly after)",
			ticket: Ticket{
				Description: "x",
				StartTime:   &now,
				DueDate:     &now,
			},
			wantErr: ErrDueBeforeStart,
		},
		{
			name: "recurrence + start_time without start_time_anchor fails",
			ticket: Ticket{
				Description:     "x",
				RecurrenceCount: int64p(1),
				RecurrenceUnit:  strp("day"),
				StartTime:       &now,
				// StartTimeAnchor missing — bug
			},
			wantErr: ErrAnchorMissing,
		},
		{
			name: "recurrence + due_date without due_date_anchor fails",
			ticket: Ticket{
				Description:     "x",
				RecurrenceCount: int64p(1),
				RecurrenceUnit:  strp("day"),
				DueDate:         &now,
				// DueDateAnchor missing — bug
			},
			wantErr: ErrAnchorMissing,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			err := validateTicket(&tc.ticket)
			if !errors.Is(err, tc.wantErr) {
				t.Errorf("got %v, want %v", err, tc.wantErr)
			}
		})
	}
}
