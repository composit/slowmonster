package clitokens

import "errors"

var (
	// ErrTokenNotFound is returned when a hash lookup matches no row.
	ErrTokenNotFound = errors.New("cli token not found")
	// ErrTokenRevoked is returned when a row exists but revoked_at is non-NULL.
	ErrTokenRevoked = errors.New("cli token has been revoked")
	// ErrAmbiguousName is returned when RevokeByName matches >1 row.
	ErrAmbiguousName = errors.New("multiple cli tokens share this name")
)
