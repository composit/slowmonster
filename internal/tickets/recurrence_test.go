package tickets_test

import (
	"testing"
	"time"

	"git.sr.ht/~mr_mattr/slowmonster/internal/tickets"
)

func TestAddMonthsClamped(t *testing.T) { //nolint:funlen // exhaustive table-driven test
	t.Parallel()

	tests := []struct {
		in     time.Time
		want   time.Time
		name   string
		months int
	}{
		{
			name:   "no clamp needed (day <= 28)",
			in:     time.Date(2025, time.January, 15, 9, 30, 0, 0, time.UTC),
			months: 1,
			want:   time.Date(2025, time.February, 15, 9, 30, 0, 0, time.UTC),
		},
		{
			name:   "Jan 30 + 1 month clamps to Feb 28 (non-leap year)",
			in:     time.Date(2025, time.January, 30, 9, 30, 0, 0, time.UTC),
			months: 1,
			want:   time.Date(2025, time.February, 28, 9, 30, 0, 0, time.UTC),
		},
		{
			name:   "Jan 30 + 1 month clamps to Feb 29 (leap year)",
			in:     time.Date(2024, time.January, 30, 9, 30, 0, 0, time.UTC),
			months: 1,
			want:   time.Date(2024, time.February, 29, 9, 30, 0, 0, time.UTC),
		},
		{
			name:   "Jan 30 + 2 months stays on the 30th",
			in:     time.Date(2025, time.January, 30, 0, 0, 0, 0, time.UTC),
			months: 2,
			want:   time.Date(2025, time.March, 30, 0, 0, 0, 0, time.UTC),
		},
		{
			name:   "Mar 31 + 1 month clamps to Apr 30",
			in:     time.Date(2025, time.March, 31, 0, 0, 0, 0, time.UTC),
			months: 1,
			want:   time.Date(2025, time.April, 30, 0, 0, 0, 0, time.UTC),
		},
		{
			name:   "year rollover",
			in:     time.Date(2025, time.November, 15, 12, 0, 0, 0, time.UTC),
			months: 3,
			want:   time.Date(2026, time.February, 15, 12, 0, 0, 0, time.UTC),
		},
		{
			name:   "12 months = 1 year exactly",
			in:     time.Date(2025, time.January, 30, 0, 0, 0, 0, time.UTC),
			months: 12,
			want:   time.Date(2026, time.January, 30, 0, 0, 0, 0, time.UTC),
		},
		{
			name:   "preserves nanoseconds",
			in:     time.Date(2025, time.January, 15, 1, 2, 3, 456, time.UTC),
			months: 1,
			want:   time.Date(2025, time.February, 15, 1, 2, 3, 456, time.UTC),
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := tickets.AddMonthsClamped(tc.in, tc.months)
			if !got.Equal(tc.want) {
				t.Errorf("got %v, want %v", got, tc.want)
			}
		})
	}
}

func TestAddYearsClamped(t *testing.T) {
	t.Parallel()

	tests := []struct {
		in    time.Time
		want  time.Time
		name  string
		years int
	}{
		{
			name:  "Feb 29 leap to non-leap year clamps to Feb 28",
			in:    time.Date(2024, time.February, 29, 9, 30, 0, 0, time.UTC),
			years: 1,
			want:  time.Date(2025, time.February, 28, 9, 30, 0, 0, time.UTC),
		},
		{
			name:  "Feb 29 leap to leap year stays Feb 29",
			in:    time.Date(2024, time.February, 29, 0, 0, 0, 0, time.UTC),
			years: 4,
			want:  time.Date(2028, time.February, 29, 0, 0, 0, 0, time.UTC),
		},
		{
			name:  "ordinary date passes through",
			in:    time.Date(2025, time.July, 15, 12, 0, 0, 0, time.UTC),
			years: 3,
			want:  time.Date(2028, time.July, 15, 12, 0, 0, 0, time.UTC),
		},
		{
			name:  "Feb 29 leap to century non-leap year clamps to Feb 28",
			in:    time.Date(2096, time.February, 29, 0, 0, 0, 0, time.UTC),
			years: 4,
			want:  time.Date(2100, time.February, 28, 0, 0, 0, 0, time.UTC),
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := tickets.AddYearsClamped(tc.in, tc.years)
			if !got.Equal(tc.want) {
				t.Errorf("got %v, want %v", got, tc.want)
			}
		})
	}
}

func TestAdvance(t *testing.T) {
	t.Parallel()

	anchor := time.Date(2025, time.January, 30, 9, 0, 0, 0, time.UTC)

	tests := []struct {
		want  time.Time
		name  string
		unit  string
		n     int64
		count int64
	}{
		{name: "day n=1 count=1", n: 1, count: 1, unit: "day", want: time.Date(2025, time.January, 31, 9, 0, 0, 0, time.UTC)},
		{name: "day n=2 count=3", n: 2, count: 3, unit: "day", want: time.Date(2025, time.February, 5, 9, 0, 0, 0, time.UTC)},
		{name: "week n=1 count=1", n: 1, count: 1, unit: "week", want: time.Date(2025, time.February, 6, 9, 0, 0, 0, time.UTC)},
		{name: "week n=2 count=2", n: 2, count: 2, unit: "week", want: time.Date(2025, time.February, 27, 9, 0, 0, 0, time.UTC)},
		{name: "month n=1 count=1 clamps", n: 1, count: 1, unit: "month", want: time.Date(2025, time.February, 28, 9, 0, 0, 0, time.UTC)},
		{name: "month n=2 count=1 sticky", n: 2, count: 1, unit: "month", want: time.Date(2025, time.March, 30, 9, 0, 0, 0, time.UTC)},
		{name: "year n=1 count=1", n: 1, count: 1, unit: "year", want: time.Date(2026, time.January, 30, 9, 0, 0, 0, time.UTC)},
		{name: "year n=2 count=3 (6 years)", n: 2, count: 3, unit: "year", want: time.Date(2031, time.January, 30, 9, 0, 0, 0, time.UTC)},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := tickets.Advance(anchor, tc.n, tc.count, tc.unit)
			if !got.Equal(tc.want) {
				t.Errorf("got %v, want %v", got, tc.want)
			}
		})
	}
}

func TestApplyRecurrence(t *testing.T) { //nolint:funlen,cyclop // many independent subtest scenarios
	t.Parallel()

	int64p := func(i int64) *int64 { return &i }
	strp := func(s string) *string { return &s }
	timep := func(tt time.Time) *time.Time { return &tt }
	float64p := func(f float64) *float64 { return &f }

	t.Run("daily start-only ticket advances to first future day and clears state", func(t *testing.T) {
		t.Parallel()

		anchor := time.Date(2025, time.January, 1, 9, 0, 0, 0, time.UTC)
		now := time.Date(2025, time.January, 5, 9, 0, 1, 0, time.UTC) // strictly past 9:00 on Jan 5

		ticket := tickets.Ticket{
			StartTime:       timep(anchor),
			StartTimeAnchor: timep(anchor),
			RecurrenceCount: int64p(1),
			RecurrenceUnit:  strp("day"),
			CompletedAt:     timep(now),
			Priority:        int64p(3),
			Order:           float64p(1.5),
		}

		tickets.ApplyRecurrence(&ticket, now)

		if ticket.StartTime == nil || !ticket.StartTime.Equal(time.Date(2025, time.January, 6, 9, 0, 0, 0, time.UTC)) {
			t.Errorf("StartTime: got %v, want 2025-01-06 09:00", ticket.StartTime)
		}

		if !ticket.StartTimeAnchor.Equal(anchor) {
			t.Errorf("StartTimeAnchor changed: %v", ticket.StartTimeAnchor)
		}

		if ticket.CompletedAt != nil {
			t.Errorf("CompletedAt not cleared: %v", ticket.CompletedAt)
		}

		if ticket.Priority != nil {
			t.Errorf("Priority not cleared: %v", *ticket.Priority)
		}

		if ticket.Order != nil {
			t.Errorf("Order not cleared: %v", *ticket.Order)
		}
	})

	t.Run("monthly sticky day-of-month: Jan 30 -> Feb 28 -> Mar 30", func(t *testing.T) {
		t.Parallel()

		anchor := time.Date(2025, time.January, 30, 0, 0, 0, 0, time.UTC)

		// First completion on Feb 1.
		first := tickets.Ticket{
			StartTime:       timep(anchor),
			StartTimeAnchor: timep(anchor),
			RecurrenceCount: int64p(1),
			RecurrenceUnit:  strp("month"),
			CompletedAt:     timep(time.Date(2025, time.February, 1, 0, 0, 0, 0, time.UTC)),
		}
		tickets.ApplyRecurrence(&first, time.Date(2025, time.February, 1, 0, 0, 0, 0, time.UTC))

		want1 := time.Date(2025, time.February, 28, 0, 0, 0, 0, time.UTC)
		if !first.StartTime.Equal(want1) {
			t.Errorf("first cycle: got %v, want %v", first.StartTime, want1)
		}

		if !first.StartTimeAnchor.Equal(anchor) {
			t.Errorf("first cycle anchor changed: %v", first.StartTimeAnchor)
		}

		// Second completion on Mar 1 — anchor is still Jan 30.
		second := tickets.Ticket{
			StartTime:       timep(want1),
			StartTimeAnchor: timep(anchor),
			RecurrenceCount: int64p(1),
			RecurrenceUnit:  strp("month"),
			CompletedAt:     timep(time.Date(2025, time.March, 1, 0, 0, 0, 0, time.UTC)),
		}
		tickets.ApplyRecurrence(&second, time.Date(2025, time.March, 1, 0, 0, 0, 0, time.UTC))

		want2 := time.Date(2025, time.March, 30, 0, 0, 0, 0, time.UTC)
		if !second.StartTime.Equal(want2) {
			t.Errorf("second cycle: got %v, want %v", second.StartTime, want2)
		}
	})

	t.Run("yearly Feb 29 leap-to-non-leap clamps to Feb 28", func(t *testing.T) {
		t.Parallel()

		anchor := time.Date(2024, time.February, 29, 0, 0, 0, 0, time.UTC)

		ticket := tickets.Ticket{
			StartTime:       timep(anchor),
			StartTimeAnchor: timep(anchor),
			RecurrenceCount: int64p(1),
			RecurrenceUnit:  strp("year"),
			CompletedAt:     timep(time.Date(2024, time.March, 1, 0, 0, 0, 0, time.UTC)),
		}
		tickets.ApplyRecurrence(&ticket, time.Date(2024, time.March, 1, 0, 0, 0, 0, time.UTC))

		want := time.Date(2025, time.February, 28, 0, 0, 0, 0, time.UTC)
		if !ticket.StartTime.Equal(want) {
			t.Errorf("got %v, want %v", ticket.StartTime, want)
		}
	})

	t.Run("both fields advance by the same N preserving relative gap", func(t *testing.T) {
		t.Parallel()

		startAnchor := time.Date(2025, time.January, 1, 0, 0, 0, 0, time.UTC)
		dueAnchor := time.Date(2025, time.January, 16, 0, 0, 0, 0, time.UTC)
		now := time.Date(2025, time.January, 20, 0, 0, 0, 0, time.UTC)

		ticket := tickets.Ticket{
			StartTime:       timep(startAnchor),
			StartTimeAnchor: timep(startAnchor),
			DueDate:         timep(dueAnchor),
			DueDateAnchor:   timep(dueAnchor),
			RecurrenceCount: int64p(1),
			RecurrenceUnit:  strp("week"),
			CompletedAt:     timep(now),
		}
		tickets.ApplyRecurrence(&ticket, now)

		// Start needs N=3 (Jan 22) to be > Jan 20; due is fine at N=1 (Jan 23).
		// We pick the larger N=3, so both advance by 3 weeks.
		wantStart := time.Date(2025, time.January, 22, 0, 0, 0, 0, time.UTC)
		wantDue := time.Date(2025, time.February, 6, 0, 0, 0, 0, time.UTC)

		if !ticket.StartTime.Equal(wantStart) {
			t.Errorf("StartTime: got %v, want %v", ticket.StartTime, wantStart)
		}

		if !ticket.DueDate.Equal(wantDue) {
			t.Errorf("DueDate: got %v, want %v", ticket.DueDate, wantDue)
		}

		// Relative gap was 15 days; should still be 15 days.
		gap := ticket.DueDate.Sub(*ticket.StartTime)
		if gap != 15*24*time.Hour {
			t.Errorf("gap: got %v, want 15d", gap)
		}
	})

	t.Run("due-only ticket advances due, leaves start nil", func(t *testing.T) {
		t.Parallel()

		anchor := time.Date(2025, time.January, 1, 0, 0, 0, 0, time.UTC)
		now := time.Date(2025, time.January, 5, 0, 0, 0, 0, time.UTC)

		ticket := tickets.Ticket{
			DueDate:         timep(anchor),
			DueDateAnchor:   timep(anchor),
			RecurrenceCount: int64p(1),
			RecurrenceUnit:  strp("day"),
			CompletedAt:     timep(now),
		}
		tickets.ApplyRecurrence(&ticket, now)

		if ticket.StartTime != nil {
			t.Errorf("StartTime should stay nil, got %v", ticket.StartTime)
		}

		want := time.Date(2025, time.January, 6, 0, 0, 0, 0, time.UTC)
		if !ticket.DueDate.Equal(want) {
			t.Errorf("DueDate: got %v, want %v", ticket.DueDate, want)
		}
	})
}

func TestApplyAnchorLifecycle(t *testing.T) { //nolint:funlen // exhaustive table-driven test
	t.Parallel()

	jan1 := time.Date(2025, time.January, 1, 9, 0, 0, 0, time.UTC)
	feb1 := time.Date(2025, time.February, 1, 9, 0, 0, 0, time.UTC)

	int64p := func(i int64) *int64 { return &i }
	strp := func(s string) *string { return &s }
	timep := func(tt time.Time) *time.Time { return &tt }

	tests := []struct {
		wantStartAnchor *time.Time
		wantDueAnchor   *time.Time
		name            string
		old             tickets.Ticket
		merged          tickets.Ticket
	}{
		{
			name: "recurrence newly added with start_time snapshots anchor",
			old:  tickets.Ticket{StartTime: timep(jan1)},
			merged: tickets.Ticket{
				StartTime:       timep(jan1),
				RecurrenceCount: int64p(1),
				RecurrenceUnit:  strp("month"),
			},
			wantStartAnchor: timep(jan1),
			wantDueAnchor:   nil,
		},
		{
			name: "recurrence newly added with due_date snapshots anchor",
			old:  tickets.Ticket{DueDate: timep(feb1)},
			merged: tickets.Ticket{
				DueDate:         timep(feb1),
				RecurrenceCount: int64p(2),
				RecurrenceUnit:  strp("week"),
			},
			wantStartAnchor: nil,
			wantDueAnchor:   timep(feb1),
		},
		{
			name: "recurrence removed clears anchors",
			old: tickets.Ticket{
				StartTime:       timep(jan1),
				StartTimeAnchor: timep(jan1),
				RecurrenceCount: int64p(1),
				RecurrenceUnit:  strp("day"),
			},
			merged: tickets.Ticket{
				StartTime:       timep(jan1),
				StartTimeAnchor: timep(jan1), // stale carryover from old, should be cleared
			},
			wantStartAnchor: nil,
			wantDueAnchor:   nil,
		},
		{
			name: "start_time changed under active recurrence updates anchor",
			old: tickets.Ticket{
				StartTime:       timep(jan1),
				StartTimeAnchor: timep(jan1),
				RecurrenceCount: int64p(1),
				RecurrenceUnit:  strp("month"),
			},
			merged: tickets.Ticket{
				StartTime:       timep(feb1),
				StartTimeAnchor: timep(jan1), // user input never carries anchor; it's old's value pre-lifecycle
				RecurrenceCount: int64p(1),
				RecurrenceUnit:  strp("month"),
			},
			wantStartAnchor: timep(feb1),
			wantDueAnchor:   nil,
		},
		{
			name: "start_time cleared under active recurrence clears its anchor only",
			old: tickets.Ticket{
				StartTime:       timep(jan1),
				StartTimeAnchor: timep(jan1),
				DueDate:         timep(feb1),
				DueDateAnchor:   timep(feb1),
				RecurrenceCount: int64p(1),
				RecurrenceUnit:  strp("month"),
			},
			merged: tickets.Ticket{
				DueDate:         timep(feb1),
				RecurrenceCount: int64p(1),
				RecurrenceUnit:  strp("month"),
			},
			wantStartAnchor: nil,
			wantDueAnchor:   timep(feb1),
		},
		{
			name: "due_date cleared under active recurrence clears its anchor only",
			old: tickets.Ticket{
				StartTime:       timep(jan1),
				StartTimeAnchor: timep(jan1),
				DueDate:         timep(feb1),
				DueDateAnchor:   timep(feb1),
				RecurrenceCount: int64p(1),
				RecurrenceUnit:  strp("month"),
			},
			merged: tickets.Ticket{
				StartTime:       timep(jan1),
				RecurrenceCount: int64p(1),
				RecurrenceUnit:  strp("month"),
			},
			wantStartAnchor: timep(jan1),
			wantDueAnchor:   nil,
		},
		{
			name: "unchanged ticket keeps anchors",
			old: tickets.Ticket{
				StartTime:       timep(jan1),
				StartTimeAnchor: timep(jan1),
				RecurrenceCount: int64p(1),
				RecurrenceUnit:  strp("month"),
			},
			merged: tickets.Ticket{
				StartTime:       timep(jan1),
				StartTimeAnchor: timep(jan1),
				RecurrenceCount: int64p(1),
				RecurrenceUnit:  strp("month"),
			},
			wantStartAnchor: timep(jan1),
			wantDueAnchor:   nil,
		},
		{
			name: "no recurrence and no anchors stays clean",
			old:  tickets.Ticket{StartTime: timep(jan1)},
			merged: tickets.Ticket{
				StartTime: timep(feb1),
			},
			wantStartAnchor: nil,
			wantDueAnchor:   nil,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			merged := tc.merged
			tickets.ApplyAnchorLifecycle(&tc.old, &merged)

			if !tickets.TimeEqualPtr(merged.StartTimeAnchor, tc.wantStartAnchor) {
				t.Errorf("StartTimeAnchor: got %v, want %v", merged.StartTimeAnchor, tc.wantStartAnchor)
			}

			if !tickets.TimeEqualPtr(merged.DueDateAnchor, tc.wantDueAnchor) {
				t.Errorf("DueDateAnchor: got %v, want %v", merged.DueDateAnchor, tc.wantDueAnchor)
			}
		})
	}
}
