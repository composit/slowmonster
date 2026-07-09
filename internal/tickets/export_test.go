package tickets

import "time"

// Test hooks exposing unexported identifiers to the external test package.

func Advance(anchor time.Time, n, count int64, unit string) time.Time {
	return advance(anchor, n, count, unit)
}

func AddMonthsClamped(t time.Time, months int) time.Time { return addMonthsClamped(t, months) }

func AddYearsClamped(t time.Time, years int) time.Time { return addYearsClamped(t, years) }

func ApplyAnchorLifecycle(old, merged *Ticket) { applyAnchorLifecycle(old, merged) }

func ApplyRecurrence(t *Ticket, now time.Time) { applyRecurrence(t, now) }

func TimeEqualPtr(a, b *time.Time) bool { return timeEqualPtr(a, b) }

func ValidateTicketFields(t *Ticket) error { return validateTicket(t) }

func CheckNotRecurringOnClose(old, updated *Ticket) error {
	return checkNotRecurringOnClose(old, updated)
}
