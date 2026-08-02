package reports

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

// ErrInvalidGoal is returned when a time goal string cannot be parsed.
var ErrInvalidGoal = errors.New("invalid time goal")

const (
	secondsPerHour   = 3600
	secondsPerMinute = 60
	maxMinutes       = 59
	colonParts       = 2
)

// ParseTimeGoal parses a time goal into seconds.
// Accepted forms:
//
//	bare decimal — hours: "2" → 7200, "1.5" → 5400
//	H:MM         — "1:30" → 5400, "0:45" → 2700 (MM must be 00–59)
//	Go duration  — "90m", "2h", "1h30m", "1.5h", "45s" (time.ParseDuration)
//
// Negative and unparseable inputs are rejected; zero is allowed.
func ParseTimeGoal(s string) (float64, error) {
	s = strings.TrimSpace(s)

	switch {
	case strings.Contains(s, ":"):
		return parseColonGoal(s)
	case strings.ContainsAny(s, "hms"):
		d, err := time.ParseDuration(s)
		if err != nil || d < 0 {
			return 0, fmt.Errorf("%w: %q", ErrInvalidGoal, s)
		}

		return d.Seconds(), nil
	}

	hours, err := strconv.ParseFloat(s, 64)

	seconds := hours * secondsPerHour
	if err != nil || hours < 0 || math.IsNaN(seconds) || math.IsInf(seconds, 0) {
		return 0, fmt.Errorf("%w: %q", ErrInvalidGoal, s)
	}

	return seconds, nil
}

// parseColonGoal parses the "H:MM" form.
func parseColonGoal(s string) (float64, error) {
	parts := strings.Split(s, ":")
	if len(parts) != colonParts {
		return 0, fmt.Errorf("%w: %q", ErrInvalidGoal, s)
	}

	h, err := strconv.Atoi(parts[0])
	if err != nil || h < 0 {
		return 0, fmt.Errorf("%w: %q", ErrInvalidGoal, s)
	}

	m, err := strconv.Atoi(parts[1])
	if err != nil || m < 0 || m > maxMinutes {
		return 0, fmt.Errorf("%w: %q", ErrInvalidGoal, s)
	}

	return float64(h)*secondsPerHour + float64(m)*secondsPerMinute, nil
}
