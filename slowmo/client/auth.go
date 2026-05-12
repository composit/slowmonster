package client

import (
	"context"
	"fmt"

	"git.sr.ht/~mr_mattr/slowmonster/api"
)

// AuthClient is the slice of AuthServ used by the CLI commands.
type AuthClient interface {
	Whoami() (*api.WhoamiResponse, error)
	ListTokens() (*api.ListTokensResponse, error)
	RevokeToken(req *api.RevokeTokenRequest) error
	RevokeCurrentToken() error
}

// Whoami calls AuthServ.Whoami.
func (s *Session) Whoami() (*api.WhoamiResponse, error) {
	resp, err := s.authsvc.Whoami(context.Background(), &api.Empty{})
	if err != nil {
		return nil, fmt.Errorf("whoami: %w", err)
	}

	return resp, nil
}

// ListTokens calls AuthServ.ListTokens.
func (s *Session) ListTokens() (*api.ListTokensResponse, error) {
	resp, err := s.authsvc.ListTokens(context.Background(), &api.Empty{})
	if err != nil {
		return nil, fmt.Errorf("list tokens: %w", err)
	}

	return resp, nil
}

// RevokeToken calls AuthServ.RevokeToken.
func (s *Session) RevokeToken(req *api.RevokeTokenRequest) error {
	if _, err := s.authsvc.RevokeToken(context.Background(), req); err != nil {
		return fmt.Errorf("revoke token: %w", err)
	}

	return nil
}

// RevokeCurrentToken calls AuthServ.RevokeCurrentToken.
func (s *Session) RevokeCurrentToken() error {
	if _, err := s.authsvc.RevokeCurrentToken(context.Background(), &api.Empty{}); err != nil {
		return fmt.Errorf("revoke current token: %w", err)
	}

	return nil
}
