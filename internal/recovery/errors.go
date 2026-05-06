package recovery

import "errors"

var (
	// ErrCodeNotFound is returned when no matching unused code exists for the user.
	ErrCodeNotFound = errors.New("recovery code not found")
	// ErrCodeAlreadyUsed is returned when a code is presented after redemption.
	ErrCodeAlreadyUsed = errors.New("recovery code already used")
	// ErrTooManyAttempts is returned when redemption is rate-limited.
	ErrTooManyAttempts = errors.New("too many recovery attempts")
)
