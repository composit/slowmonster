package api

import (
	"context"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"git.sr.ht/~mr_mattr/slowmonster/internal/auth"
)

// CreateUser adds a new user to the system.
func (s *Server) CreateUser(ctx context.Context, u *User) (*User, error) {
	nu, err := auth.CreateUser(ctx, aToUser(u))
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to create user: %s", err)
	}

	return userToA(nu), nil
}

func userToA(u *auth.User) *User {
	return &User{
		Id:       u.ID,
		Username: u.Username,
	}
}

func aToUser(u *User) *auth.User {
	return &auth.User{
		ID:       u.GetId(),
		Username: u.GetUsername(),
		Password: u.GetPassword(),
	}
}
