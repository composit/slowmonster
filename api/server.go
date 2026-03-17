// Package api provides gRPC server handlers for the slowmonster API.
package api

import "git.sr.ht/~mr_mattr/slowmonster/internal/auth"

// Authenticator handles user authentication.
type Authenticator interface {
	Login(username, password, privateKeyFile string) (auth.Session, error)
}

// Server represents the gRPC server.
type Server struct {
	Auth           Authenticator
	PrivateKeyFile string
}
