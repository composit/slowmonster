package webauthn

import "errors"

var (
	// ErrSessionNotFound is returned when /finish receives no matching session ID.
	ErrSessionNotFound = errors.New("webauthn session not found")
	// ErrSessionExpired is returned when a session ID is found but past TTL.
	ErrSessionExpired = errors.New("webauthn session expired")
	// ErrCounterRegression indicates the asserted sign_count is less than or
	// equal to the stored value, suggesting credential cloning.
	ErrCounterRegression = errors.New("webauthn sign-count regression (possible clone)")
)
