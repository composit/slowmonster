// Package devicecodes implements the RFC 8628 device authorization grant
// state machine: code generation, persistence, and approval/redemption.
package devicecodes

import "errors"

var (
	// ErrNotFound is returned when a device_code or user_code lookup misses.
	ErrNotFound = errors.New("device code not found")
	// ErrExpired is returned when the row exists but expires_at is in the past.
	ErrExpired = errors.New("device code expired")
	// ErrAlreadyApproved is returned when the device code has already been approved.
	ErrAlreadyApproved = errors.New("device code already approved")
	// ErrAlreadyDenied is returned when the device code has already been denied.
	ErrAlreadyDenied = errors.New("device code already denied")
	// ErrNotApproved is returned when a device code is redeemed before approval.
	ErrNotApproved = errors.New("device code not yet approved")
	// ErrPolledTooFast is returned by the poll guard when /oauth/token is
	// hit again before the enforced interval has elapsed.
	ErrPolledTooFast = errors.New("polled too fast")
)
