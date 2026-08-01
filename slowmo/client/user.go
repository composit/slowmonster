package client

import (
	"context"
	"fmt"

	"git.sr.ht/~mr_mattr/slowmonster/api"
)

// UserClient is the interface to the user-profile API.
type UserClient interface {
	GetCurrentUser(ctx context.Context) (*api.User, error)
	Signup(ctx context.Context, u *api.User) (*api.User, error)
}

// GetCurrentUser calls the API to fetch the authenticated user's profile.
func (s *Session) GetCurrentUser(ctx context.Context) (*api.User, error) {
	u, err := s.users.GetCurrentUser(ctx, &api.GetCurrentUserRequest{})
	if err != nil {
		return nil, fmt.Errorf("get current user: %w", err)
	}

	return u, nil
}

// Signup calls the signup method on the API
func (s *Session) Signup(ctx context.Context, u *api.User) (*api.User, error) {
	resp, err := s.users.CreateUser(ctx, u)
	if err != nil {
		return &api.User{}, fmt.Errorf("failed creating user: %w", err)
	}

	return resp, nil
}
