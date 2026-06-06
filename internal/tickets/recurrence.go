package tickets

import "time"

// Recurrence unit values stored in the recurrence_unit column.
const (
	recurrenceUnitDay   = "day"
	recurrenceUnitWeek  = "week"
	recurrenceUnitMonth = "month"
	recurrenceUnitYear  = "year"
)

const (
	daysPerWeek   = 7
	monthsPerYear = 12
)

// advance returns anchor shifted forward by n full intervals, where each
// interval is `count` of the given unit. Day and week use exact arithmetic.
// Month and year use sticky day-of-month clamping (see addMonthsClamped /
// addYearsClamped).
func advance(anchor time.Time, n, count int64, unit string) time.Time {
	steps := int(n * count)

	switch unit {
	case recurrenceUnitDay:
		return anchor.AddDate(0, 0, steps)
	case recurrenceUnitWeek:
		return anchor.AddDate(0, 0, daysPerWeek*steps)
	case recurrenceUnitMonth:
		return addMonthsClamped(anchor, steps)
	case recurrenceUnitYear:
		return addYearsClamped(anchor, steps)
	}

	// Unreachable in production — validateTicket rejects unknown units.
	return anchor
}

// addMonthsClamped advances t by `months` calendar months, clamping the day
// of month to the last day of the target month if it would overflow. Time of
// day and location are preserved.
//
// Example: Jan 30 + 1 month → Feb 28 (or Feb 29 in a leap year), not Mar 2.
//
// `months` must be non-negative; negative values produce undefined results.
func addMonthsClamped(t time.Time, months int) time.Time {
	year, month, day := t.Date()
	totalMonth := int(month) - 1 + months
	newYear := year + totalMonth/monthsPerYear
	newMonth := time.Month(totalMonth%monthsPerYear + 1)

	// Day 0 of (newMonth+1) is the last day of newMonth.
	lastDay := time.Date(newYear, newMonth+1, 0, 0, 0, 0, 0, t.Location()).Day()
	if day > lastDay {
		day = lastDay
	}

	return time.Date(newYear, newMonth, day, t.Hour(), t.Minute(), t.Second(), t.Nanosecond(), t.Location())
}

// addYearsClamped advances t by `years` calendar years. Only Feb 29 into a
// non-leap year requires clamping (to Feb 28); all other dates pass through.
//
// `years` must be non-negative; negative values produce undefined results.
func addYearsClamped(t time.Time, years int) time.Time {
	year, month, day := t.Date()
	newYear := year + years

	if month == time.February && day == 29 && !isLeapYear(newYear) {
		day = 28
	}

	return time.Date(newYear, month, day, t.Hour(), t.Minute(), t.Second(), t.Nanosecond(), t.Location())
}

// isLeapYear reports whether year is a leap year under the proleptic Gregorian calendar.
func isLeapYear(year int) bool {
	if year%400 == 0 {
		return true
	}

	if year%100 == 0 {
		return false
	}

	return year%4 == 0
}

// applyAnchorLifecycle maintains the start_time_anchor and due_date_anchor
// fields on `merged` according to the rules in the spec. Must be called
// after merging user input but before validateTicket and any recurrence
// shift. `old` is the ticket as loaded from the DB. `merged` is what the
// user is asking us to write.
func applyAnchorLifecycle(old, merged *Ticket) {
	mergedHasRecurrence := merged.RecurrenceCount != nil
	oldHadRecurrence := old.RecurrenceCount != nil

	if !mergedHasRecurrence {
		merged.StartTimeAnchor = nil
		merged.DueDateAnchor = nil

		return
	}

	if !oldHadRecurrence {
		merged.StartTimeAnchor = clonePtr(merged.StartTime)
		merged.DueDateAnchor = clonePtr(merged.DueDate)

		return
	}

	// Recurrence active in both old and merged. Re-anchor on retarget; else
	// preserve the existing anchors.
	switch {
	case merged.StartTime == nil:
		merged.StartTimeAnchor = nil
	case !timeEqualPtr(old.StartTime, merged.StartTime):
		merged.StartTimeAnchor = clonePtr(merged.StartTime)
	default:
		merged.StartTimeAnchor = clonePtr(old.StartTimeAnchor)
	}

	switch {
	case merged.DueDate == nil:
		merged.DueDateAnchor = nil
	case !timeEqualPtr(old.DueDate, merged.DueDate):
		merged.DueDateAnchor = clonePtr(merged.DueDate)
	default:
		merged.DueDateAnchor = clonePtr(old.DueDateAnchor)
	}
}

// clonePtr returns a pointer to a value-copy of *t, or nil if t is nil.
// The caller may freely mutate the source without affecting the clone.
func clonePtr(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}

	v := *t

	return &v
}

// timeEqualPtr compares two optional time pointers for equality using
// time.Time.Equal. Two nil pointers are considered equal.
func timeEqualPtr(a, b *time.Time) bool {
	if a == nil || b == nil {
		return a == b
	}

	return a.Equal(*b)
}

// applyRecurrence shifts start_time / due_date forward to the next future
// occurrence relative to `now`, then clears completed_at, priority, and
// order. Anchors are not touched. Caller must have already verified the
// trigger fires (old.CompletedAt nil, merged.CompletedAt non-nil, recurrence
// set).
func applyRecurrence(t *Ticket, now time.Time) {
	if t.RecurrenceCount == nil || t.RecurrenceUnit == nil {
		return
	}

	count := *t.RecurrenceCount
	unit := *t.RecurrenceUnit

	for n := int64(1); ; n++ {
		var startNext, dueNext time.Time

		startOK := t.StartTimeAnchor == nil
		if !startOK {
			startNext = advance(*t.StartTimeAnchor, n, count, unit)
			startOK = startNext.After(now)
		}

		dueOK := t.DueDateAnchor == nil
		if !dueOK {
			dueNext = advance(*t.DueDateAnchor, n, count, unit)
			dueOK = dueNext.After(now)
		}

		if startOK && dueOK {
			if t.StartTimeAnchor != nil {
				t.StartTime = &startNext
			}

			if t.DueDateAnchor != nil {
				t.DueDate = &dueNext
			}

			break
		}
	}

	t.CompletedAt = nil
	t.Priority = nil
	t.Order = nil
}
