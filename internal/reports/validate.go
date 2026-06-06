// Package reports owns report definitions and their execution.
package reports

import (
	"errors"
	"fmt"
	"regexp"
)

// Metric and style values accepted in report entries.
const (
	metricTime   = "time"
	metricAmount = "amount"
	styleTotal   = "total"
	styleAverage = "average"
)

// ErrInvalidName is returned when a report name doesn't match the allowed pattern.
var ErrInvalidName = errors.New("invalid report name")

// ErrInvalidMetric is returned when a metric is not "time" or "amount".
var ErrInvalidMetric = errors.New("invalid metric")

// ErrInvalidStyle is returned when a style is not "total" or "average".
var ErrInvalidStyle = errors.New("invalid style")

// ErrInvalidPeriodWeeks is returned when a period in weeks is not a positive integer.
var ErrInvalidPeriodWeeks = errors.New("invalid period weeks")

// NameRegex is the regex enforced both client-side and at the DB CHECK level.
var NameRegex = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)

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
	case metricTime, metricAmount:
		return nil
	}

	return fmt.Errorf("%w: %q", ErrInvalidMetric, metric)
}

// ValidateStyle returns nil if style is "total" or "average".
func ValidateStyle(style string) error {
	switch style {
	case styleTotal, styleAverage:
		return nil
	}

	return fmt.Errorf("%w: %q", ErrInvalidStyle, style)
}

// ValidatePeriodWeeks returns nil if weeks is a positive integer.
func ValidatePeriodWeeks(weeks int32) error {
	if weeks <= 0 {
		return fmt.Errorf("%w: %d", ErrInvalidPeriodWeeks, weeks)
	}

	return nil
}
