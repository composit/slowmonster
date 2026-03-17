package api

import (
	"context"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// Create authenticates a user and returns a session token.
func (s *Server) Create(_ context.Context, l *Login) (*Session, error) {
	sess, err := s.Auth.Login(l.GetUsername(), l.GetPassword(), s.PrivateKeyFile)
	if err != nil {
		return nil, status.Errorf(codes.PermissionDenied, "%s", err.Error())
	}

	return &Session{
		Token: sess.Token,
	}, nil
}
