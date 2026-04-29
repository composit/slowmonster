// Package reports owns report definitions and their execution.
package reports

import (
	"errors"
	"fmt"
	"regexp"
)

// ErrInvalidName is returned when a report name doesn't match the allowed pattern.
var ErrInvalidName = errors.New("invalid report name")

// ErrInvalidMetric is returned when a metric is not "time" or "amount".
var ErrInvalidMetric = errors.New("invalid metric")

// ErrInvalidStyle is returned when a style is not "total" or "average".
var ErrInvalidStyle = errors.New("invalid style")

// ErrInvalidPeriod is returned when a period is not one of day/week/month/year.
var ErrInvalidPeriod = errors.New("invalid period")

// NameRegex is the regex enforced both client-side and at the DB CHECK level.
var NameRegex = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`) //nolint:gochecknoglobals // compiled once

// ValidateName returns nil if name is filename-safe and matches the DB CHECK.
func ValidateName(name string) error {
	if !NameRegex.MatchString(name) {
		return fmt.Errorf("%w: %q", ErrInvalidName, name)
	}

	return nil
}

// ValidateMetric returns nil if metric is "time" or "amount".
func ValidateMetric(metric string) error {
	switch metric {
	case "time", "amount":
		return nil
	}

	return fmt.Errorf("%w: %q", ErrInvalidMetric, metric)
}

// ValidateStyle returns nil if style is "total" or "average".
func ValidateStyle(style string) error {
	switch style {
	case "total", "average":
		return nil
	}

	return fmt.Errorf("%w: %q", ErrInvalidStyle, style)
}

// ValidatePeriod returns nil if period is one of "day", "week", "month", "year".
func ValidatePeriod(period string) error {
	switch period {
	case "day", "week", "month", "year":
		return nil
	}

	return fmt.Errorf("%w: %q", ErrInvalidPeriod, period)
}
