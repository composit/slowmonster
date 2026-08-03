package cmd

import (
	"fmt"
	"time"
)

const (
	flagTimeFormat = "2006-01-02T15:04:05"
	flagDateFormat = "2006-01-02"
)

// parseTime parses a flag value in the user's location. It accepts a full
// datetime (2006-01-02T15:04:05) or a bare date (2006-01-02, meaning
// midnight local). An empty string parses to the zero time with no error.
func parseTime(t string, l *time.Location) (time.Time, error) {
	if t == "" {
		return time.Time{}, nil
	}

	parsed, err := time.ParseInLocation(flagTimeFormat, t, l)
	if err == nil {
		return parsed, nil
	}

	parsed, dateErr := time.ParseInLocation(flagDateFormat, t, l)
	if dateErr != nil {
		return time.Time{}, fmt.Errorf("failed to parse time %q (accepted formats %q, %q): %w", t, flagTimeFormat, flagDateFormat, err)
	}

	return parsed, nil
}

// timesRange resolves --since/--until flag values into started_at query
// bounds. An empty since defaults to one week before now; an empty until
// means no upper bound.
func timesRange(since, until string, now time.Time, l *time.Location) (*time.Time, *time.Time, error) { //nolint:gocritic // two *time.Time returns are intentional; naming them triggers nonamedreturns
	s := now.AddDate(0, 0, -7)

	if since != "" {
		parsed, err := parseTime(since, l)
		if err != nil {
			return nil, nil, fmt.Errorf("--since: %w", err)
		}

		s = parsed
	}

	var u *time.Time

	if until != "" {
		parsed, err := parseTime(until, l)
		if err != nil {
			return nil, nil, fmt.Errorf("--until: %w", err)
		}

		u = &parsed
	}

	return &s, u, nil
}
