package api

import (
	"context"
	"fmt"

	"git.sr.ht/~mr_mattr/slowmonster/internal/auth"
)

// RealAuth implements Authenticator using the auth package.
type RealAuth struct{}

// Login delegates to auth.Login.
func (RealAuth) Login(ctx context.Context, username, password, privateKeyFile string) (auth.Session, error) {
	sess, err := auth.Login(ctx, username, password, privateKeyFile)
	if err != nil {
		return auth.Session{}, fmt.Errorf("auth login: %w", err)
	}

	return sess, nil
}
