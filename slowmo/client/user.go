package client

import (
	"context"
	"fmt"

	"git.sr.ht/~mr_mattr/slowmonster/api"
)

// UserClient is the interface to the user api
type UserClient interface {
	Signup(u *api.User) (*api.User, error)
}

// Signup calls the signup method on the API
func (s *Session) Signup(u *api.User) (*api.User, error) {
	c := api.NewUserServClient(s.Conn)

	resp, err := c.CreateUser(context.Background(), u)
	if err != nil {
		return &api.User{}, fmt.Errorf("failed creating user: %w", err)
	}

	return resp, nil
}
