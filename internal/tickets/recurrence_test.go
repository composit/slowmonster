package tickets

import (
	"testing"
	"time"
)

func TestAddMonthsClamped(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		in     time.Time
		months int
		want   time.Time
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

			got := addMonthsClamped(tc.in, tc.months)
			if !got.Equal(tc.want) {
				t.Errorf("got %v, want %v", got, tc.want)
			}
		})
	}
}

func TestAddYearsClamped(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		in    time.Time
		years int
		want  time.Time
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

			got := addYearsClamped(tc.in, tc.years)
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
		name  string
		n     int64
		count int64
		unit  string
		want  time.Time
	}{
		{"day n=1 count=1", 1, 1, "day", time.Date(2025, time.January, 31, 9, 0, 0, 0, time.UTC)},
		{"day n=2 count=3", 2, 3, "day", time.Date(2025, time.February, 5, 9, 0, 0, 0, time.UTC)},
		{"week n=1 count=1", 1, 1, "week", time.Date(2025, time.February, 6, 9, 0, 0, 0, time.UTC)},
		{"week n=2 count=2", 2, 2, "week", time.Date(2025, time.February, 27, 9, 0, 0, 0, time.UTC)},
		{"month n=1 count=1 clamps", 1, 1, "month", time.Date(2025, time.February, 28, 9, 0, 0, 0, time.UTC)},
		{"month n=2 count=1 sticky", 2, 1, "month", time.Date(2025, time.March, 30, 9, 0, 0, 0, time.UTC)},
		{"year n=1 count=1", 1, 1, "year", time.Date(2026, time.January, 30, 9, 0, 0, 0, time.UTC)},
		{"year n=2 count=3 (6 years)", 2, 3, "year", time.Date(2031, time.January, 30, 9, 0, 0, 0, time.UTC)},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := advance(anchor, tc.n, tc.count, tc.unit)
			if !got.Equal(tc.want) {
				t.Errorf("got %v, want %v", got, tc.want)
			}
		})
	}
}

func TestApplyAnchorLifecycle(t *testing.T) {
	t.Parallel()

	jan1 := time.Date(2025, time.January, 1, 9, 0, 0, 0, time.UTC)
	feb1 := time.Date(2025, time.February, 1, 9, 0, 0, 0, time.UTC)

	int64p := func(i int64) *int64 { return &i }
	strp := func(s string) *string { return &s }
	timep := func(tt time.Time) *time.Time { return &tt }

	tests := []struct {
		name            string
		old             Ticket
		merged          Ticket
		wantStartAnchor *time.Time
		wantDueAnchor   *time.Time
	}{
		{
			name: "recurrence newly added with start_time snapshots anchor",
			old:  Ticket{StartTime: timep(jan1)},
			merged: Ticket{
				StartTime:       timep(jan1),
				RecurrenceCount: int64p(1),
				RecurrenceUnit:  strp("month"),
			},
			wantStartAnchor: timep(jan1),
			wantDueAnchor:   nil,
		},
		{
			name: "recurrence newly added with due_date snapshots anchor",
			old:  Ticket{DueDate: timep(feb1)},
			merged: Ticket{
				DueDate:         timep(feb1),
				RecurrenceCount: int64p(2),
				RecurrenceUnit:  strp("week"),
			},
			wantStartAnchor: nil,
			wantDueAnchor:   timep(feb1),
		},
		{
			name: "recurrence removed clears anchors",
			old: Ticket{
				StartTime:       timep(jan1),
				StartTimeAnchor: timep(jan1),
				RecurrenceCount: int64p(1),
				RecurrenceUnit:  strp("day"),
			},
			merged: Ticket{
				StartTime:       timep(jan1),
				StartTimeAnchor: timep(jan1), // stale carryover from old, should be cleared
			},
			wantStartAnchor: nil,
			wantDueAnchor:   nil,
		},
		{
			name: "start_time changed under active recurrence updates anchor",
			old: Ticket{
				StartTime:       timep(jan1),
				StartTimeAnchor: timep(jan1),
				RecurrenceCount: int64p(1),
				RecurrenceUnit:  strp("month"),
			},
			merged: Ticket{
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
			old: Ticket{
				StartTime:       timep(jan1),
				StartTimeAnchor: timep(jan1),
				DueDate:         timep(feb1),
				DueDateAnchor:   timep(feb1),
				RecurrenceCount: int64p(1),
				RecurrenceUnit:  strp("month"),
			},
			merged: Ticket{
				DueDate:         timep(feb1),
				RecurrenceCount: int64p(1),
				RecurrenceUnit:  strp("month"),
			},
			wantStartAnchor: nil,
			wantDueAnchor:   timep(feb1),
		},
		{
			name: "due_date cleared under active recurrence clears its anchor only",
			old: Ticket{
				StartTime:       timep(jan1),
				StartTimeAnchor: timep(jan1),
				DueDate:         timep(feb1),
				DueDateAnchor:   timep(feb1),
				RecurrenceCount: int64p(1),
				RecurrenceUnit:  strp("month"),
			},
			merged: Ticket{
				StartTime:       timep(jan1),
				RecurrenceCount: int64p(1),
				RecurrenceUnit:  strp("month"),
			},
			wantStartAnchor: timep(jan1),
			wantDueAnchor:   nil,
		},
		{
			name: "unchanged ticket keeps anchors",
			old: Ticket{
				StartTime:       timep(jan1),
				StartTimeAnchor: timep(jan1),
				RecurrenceCount: int64p(1),
				RecurrenceUnit:  strp("month"),
			},
			merged: Ticket{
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
			old:  Ticket{StartTime: timep(jan1)},
			merged: Ticket{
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
			applyAnchorLifecycle(&tc.old, &merged)

			if !timeEqualPtr(merged.StartTimeAnchor, tc.wantStartAnchor) {
				t.Errorf("StartTimeAnchor: got %v, want %v", merged.StartTimeAnchor, tc.wantStartAnchor)
			}

			if !timeEqualPtr(merged.DueDateAnchor, tc.wantDueAnchor) {
				t.Errorf("DueDateAnchor: got %v, want %v", merged.DueDateAnchor, tc.wantDueAnchor)
			}
		})
	}
}
