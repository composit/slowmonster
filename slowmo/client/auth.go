package client

import (
	"context"
	"fmt"

	"git.sr.ht/~mr_mattr/slowmonster/api"
)

// AuthClient is the slice of AuthServ used by the CLI commands.
type AuthClient interface {
	Whoami(ctx context.Context) (*api.WhoamiResponse, error)
	ListTokens(ctx context.Context) (*api.ListTokensResponse, error)
	RevokeToken(ctx context.Context, req *api.RevokeTokenRequest) error
	RevokeCurrentToken(ctx context.Context) error
}

// Whoami calls AuthServ.Whoami.
func (s *Session) Whoami(ctx context.Context) (*api.WhoamiResponse, error) {
	resp, err := s.authsvc.Whoami(ctx, &api.Empty{})
	if err != nil {
		return nil, fmt.Errorf("whoami: %w", err)
	}

	return resp, nil
}

// ListTokens calls AuthServ.ListTokens.
func (s *Session) ListTokens(ctx context.Context) (*api.ListTokensResponse, error) {
	resp, err := s.authsvc.ListTokens(ctx, &api.Empty{})
	if err != nil {
		return nil, fmt.Errorf("list tokens: %w", err)
	}

	return resp, nil
}

// RevokeToken calls AuthServ.RevokeToken.
func (s *Session) RevokeToken(ctx context.Context, req *api.RevokeTokenRequest) error {
	if _, err := s.authsvc.RevokeToken(ctx, req); err != nil {
		return fmt.Errorf("revoke token: %w", err)
	}

	return nil
}

// RevokeCurrentToken calls AuthServ.RevokeCurrentToken.
func (s *Session) RevokeCurrentToken(ctx context.Context) error {
	if _, err := s.authsvc.RevokeCurrentToken(ctx, &api.Empty{}); err != nil {
		return fmt.Errorf("revoke current token: %w", err)
	}

	return nil
}
