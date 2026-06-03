// Package oauth implements slowmonster's OAuth 2.1 Authorization Server.
package oauth

import "errors"

var (
	// ErrClientNotFound is returned when a client_id lookup misses.
	ErrClientNotFound = errors.New("oauth: client not found")
	// ErrRedirectURIMismatch is returned when a redirect_uri is not in the registered set.
	ErrRedirectURIMismatch = errors.New("oauth: redirect_uri does not match registered URIs")
	// ErrCodeNotFound is returned when an authorization code lookup misses.
	ErrCodeNotFound = errors.New("oauth: authorization code not found")
	// ErrCodeExpired is returned when an authorization code has passed its expires_at.
	ErrCodeExpired = errors.New("oauth: authorization code expired")
	// ErrCodeAlreadyRedeemed is returned when an authorization code has been redeemed once already.
	ErrCodeAlreadyRedeemed = errors.New("oauth: authorization code already redeemed")
	// ErrPKCEVerifierMismatch is returned when an incoming code_verifier does not match the stored code_challenge.
	ErrPKCEVerifierMismatch = errors.New("oauth: pkce verifier does not match challenge")
	// ErrRefreshTokenNotFound is returned when a refresh-token lookup misses or the token was already rotated/revoked.
	ErrRefreshTokenNotFound = errors.New("oauth: refresh token not found")
	// ErrRefreshTokenExpired is returned when a refresh token has passed its expires_at.
	ErrRefreshTokenExpired = errors.New("oauth: refresh token expired")
	// ErrInvalidScope is returned when a requested scope is not in the allowed set or exceeds an existing grant.
	ErrInvalidScope = errors.New("oauth: requested scope not allowed")
	// ErrGrantNotFound is returned when no remembered consent exists for (user, client).
	ErrGrantNotFound = errors.New("oauth: grant not found")
)
