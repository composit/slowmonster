// Package invoice generates monthly invoice data for a parent ticket.
package invoice

import (
	"errors"
	"fmt"
	"time"
)

// ErrInvalidYear is returned when MonthRange receives a year outside [1900, 2200].
var ErrInvalidYear = errors.New("invalid year")

// ErrInvalidMonth is returned when MonthRange receives a month outside [1, 12].
var ErrInvalidMonth = errors.New("invalid month")

const (
	minYear = 1900
	maxYear = 2200
)

// MonthRange returns the half-open interval [start, end) covering the calendar
// month in loc. If loc is nil it falls back to time.UTC. Year must be within
// [1900, 2200] and month must be in [1, 12], otherwise the corresponding
// sentinel error is returned.
func MonthRange(loc *time.Location, year int, month time.Month) (time.Time, time.Time, error) { //nolint:gocritic // unnamedResult: (start, end, error) result types are self-evident
	if loc == nil {
		loc = time.UTC
	}

	if year < minYear || year > maxYear {
		return time.Time{}, time.Time{}, fmt.Errorf("%w: %d", ErrInvalidYear, year)
	}

	if month < time.January || month > time.December {
		return time.Time{}, time.Time{}, fmt.Errorf("%w: %d", ErrInvalidMonth, month)
	}

	start := time.Date(year, month, 1, 0, 0, 0, 0, loc)
	end := start.AddDate(0, 1, 0)

	return start, end, nil
}
