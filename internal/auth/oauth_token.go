package auth

import (
	"context"
	"errors"
	"fmt"
	"time"

	jwt "github.com/dgrijalva/jwt-go"
	"github.com/google/uuid"
)

// OAuthAccessInput holds the fields used by MintOAuthAccess.
type OAuthAccessInput struct {
	Issuer         string
	Audience       string
	Scope          string
	PrivateKeyFile string
	Lifetime       time.Duration
	UserID         uuid.UUID
}

// ErrMissingOAuthInput is returned when a required OAuthAccessInput field is empty.
var ErrMissingOAuthInput = errors.New("auth: missing oauth access input field")

// MintOAuthAccess returns a fresh signed JWT carrying the OAuth-standard
// iss/sub/aud/scope claims in addition to the existing user_id claim
// the gRPC interceptor reads.
//
//nolint:gocritic // hugeParam: in is passed by value to keep this exported API stable for callers.
func MintOAuthAccess(ctx context.Context, in OAuthAccessInput) (string, error) {
	if in.UserID == uuid.Nil || in.Issuer == "" || in.Audience == "" ||
		in.PrivateKeyFile == "" || in.Lifetime <= 0 {
		return "", fmt.Errorf("MintOAuthAccess: %w", ErrMissingOAuthInput)
	}

	now := time.Now()
	claims := jwt.MapClaims{
		"iss":     in.Issuer,
		"sub":     in.UserID.String(),
		"aud":     in.Audience,
		"scope":   in.Scope,
		"user_id": in.UserID.String(),
		"iat":     now.Unix(),
		"exp":     now.Add(in.Lifetime).Unix(),
	}

	return signClaims(ctx, claims, in.PrivateKeyFile)
}
