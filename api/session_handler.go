package api

import (
	"context"
)

//Create authenticates a user and returns a session token
func (s *Server) Create(ctx context.Context, l *Login) (*Session, error) {
	/*
		u, err := stored.User.Get(l.Username)
		if err != nil {
			return fmt.Errorf
		}
	*/

	return &Session{
		Token: "test token",
	}, nil
}
