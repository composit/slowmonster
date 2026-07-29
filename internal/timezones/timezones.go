// Package timezones loads and validates IANA timezone names.
package timezones

//go:generate go run ./gen/main.go

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"
)

// ErrInvalid is returned by Validate when the name is not a known IANA zone.
var ErrInvalid = errors.New("invalid timezone")

// Load returns the *time.Location for an IANA name. nil, empty, or unknown
// names fall back to time.UTC. Unknown names are logged at WARN.
func Load(ctx context.Context, name *string) *time.Location {
	if name == nil || *name == "" {
		return time.UTC
	}

	loc, err := time.LoadLocation(*name)
	if err != nil {
		slog.WarnContext(ctx, "unknown timezone, falling back to UTC", "name", *name, "error", err)

		return time.UTC
	}

	return loc
}

// Validate returns nil if name is a known IANA zone, ErrInvalid otherwise.
func Validate(name string) error {
	if name == "" {
		return fmt.Errorf("%w: empty", ErrInvalid)
	}

	if _, err := time.LoadLocation(name); err != nil {
		return fmt.Errorf("%w: %s", ErrInvalid, name)
	}

	return nil
}
