package mcpserver

import (
	"errors"
	"fmt"
	"time"
)

// errEmptyTimestamp is returned by parseRFC3339 for an empty input string.
var errEmptyTimestamp = errors.New("empty timestamp")

// parseRFC3339 returns the UnixNano value of s parsed as RFC 3339. Empty
// string returns an error so callers can distinguish "not set" from
// "explicit zero".
func parseRFC3339(s string) (int64, error) {
	if s == "" {
		return 0, errEmptyTimestamp
	}

	t, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		// Try plain RFC3339 (no fractional seconds).
		t, err = time.Parse(time.RFC3339, s)
		if err != nil {
			return 0, fmt.Errorf("parse timestamp %q: %w", s, err)
		}
	}

	return t.UnixNano(), nil
}

// formatUnixNano renders ns as an RFC 3339 UTC string. The zero value
// renders to "" so callers can detect unset fields. Nanos with trailing
// zeros are trimmed by time.Format.
func formatUnixNano(ns int64) string {
	if ns == 0 {
		return ""
	}

	return time.Unix(0, ns).UTC().Format(time.RFC3339Nano)
}
