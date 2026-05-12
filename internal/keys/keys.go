// Package keys provides context key types and utilities for request metadata.
package keys

import (
	"crypto/rand"
	"encoding/hex"
)

const (
	// RequestIDMetadataKey is the gRPC metadata key for the request correlation ID.
	RequestIDMetadataKey = "request-id"

	requestIDBytes = 8
)

// UserID identifies the user in the request context.
type UserID struct{}

// RequestID identifies the correlation ID for a request.
type RequestID struct{}

// Timezone is the *time.Location resolved for the authenticated user.
type Timezone struct{}

// TimezoneIsSet is a bool: true iff the user has a non-NULL timezone in the DB.
// Used by the layout to decide whether to emit the auto-detect <script>.
type TimezoneIsSet struct{}

// CLITokenID is the cli_tokens.id of the token that authenticated the
// current request, if any. Only set when authentication succeeded via
// the opaque-token path; JWT-authenticated requests do not set this.
type CLITokenID struct{}

// GenerateRequestID returns a random hex-encoded request correlation ID.
func GenerateRequestID() string {
	b := make([]byte, requestIDBytes)
	if _, err := rand.Read(b); err != nil {
		return "unknown"
	}

	return hex.EncodeToString(b)
}
