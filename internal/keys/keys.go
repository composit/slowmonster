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

// GenerateRequestID returns a random hex-encoded request correlation ID.
func GenerateRequestID() string {
	b := make([]byte, requestIDBytes)
	if _, err := rand.Read(b); err != nil {
		return "unknown"
	}

	return hex.EncodeToString(b)
}
