// Package version exposes the build version and build time stamped into the
// binary at build time via -ldflags -X.
package version

import "time"

// Set at build time, e.g.:
//
//	go build -ldflags "-X git.sr.ht/~mr_mattr/slowmonster/internal/version.Version=v1.2.3 \
//	  -X git.sr.ht/~mr_mattr/slowmonster/internal/version.BuildTime=2026-07-29T18:04:11Z"
//
//nolint:gochecknoglobals // -ldflags -X injection targets must be package variables
var (
	// Version is the semver build version ("dev" when not stamped).
	Version = "dev"
	// BuildTime is the RFC3339 UTC build timestamp (empty when not stamped).
	BuildTime = ""
)

// The functions below are pure accessors over build-time constants; they take
// no context.Context (documented exception in the design spec).

// String renders "v1.2.3 (built 2026-07-29T18:04:11Z)", omitting the
// parenthetical when BuildTime is unset.
func String() string {
	if BuildTime == "" {
		return Version
	}

	return Version + " (built " + BuildTime + ")"
}

// BuildTimeParsed parses BuildTime; ok is false when it is empty or invalid.
func BuildTimeParsed() (time.Time, bool) {
	t, err := time.Parse(time.RFC3339, BuildTime)
	if err != nil {
		return time.Time{}, false
	}

	return t, true
}
