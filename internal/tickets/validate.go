package tickets

import "errors"

// Validation sentinel errors. Each is mapped at the surface (gRPC, web,
// sync) to a user-facing message.
var (
	ErrRecurrenceIncomplete  = errors.New("recurrence_count and recurrence_unit must be set together")
	ErrRecurrenceNonPositive = errors.New("recurrence_count must be at least 1")
	ErrRecurrenceUnitInvalid = errors.New("recurrence_unit must be one of: day, week, month, year")
	ErrRecurrenceNeedsAnchor = errors.New("a recurring ticket requires start_time")
	ErrAnchorMissing         = errors.New("recurrence anchor not set; this is a server-side bug")
)

// isValidRecurrenceUnit reports whether unit is one of the accepted values.
func isValidRecurrenceUnit(unit string) bool {
	switch unit {
	case recurrenceUnitDay, recurrenceUnitWeek, recurrenceUnitMonth, recurrenceUnitYear:
		return true
	default:
		return false
	}
}

// validateTicket checks cross-field invariants. Database CHECK constraints
// catch the same recurrence-shape errors, but this layer surfaces them as
// typed errors with friendlier messages.
func validateTicket(t *Ticket) error {
	hasCount := t.RecurrenceCount != nil
	hasUnit := t.RecurrenceUnit != nil

	if hasCount != hasUnit {
		return ErrRecurrenceIncomplete
	}

	if hasCount {
		return validateRecurrence(t)
	}

	return nil
}

// validateRecurrence checks the recurrence-specific invariants. It must only
// be called when RecurrenceCount and RecurrenceUnit are both set.
func validateRecurrence(t *Ticket) error {
	if *t.RecurrenceCount < 1 {
		return ErrRecurrenceNonPositive
	}

	if !isValidRecurrenceUnit(*t.RecurrenceUnit) {
		return ErrRecurrenceUnitInvalid
	}

	if t.StartTime == nil {
		return ErrRecurrenceNeedsAnchor
	}

	if t.StartTimeAnchor == nil {
		return ErrAnchorMissing
	}

	return nil
}
