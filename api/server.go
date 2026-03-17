package api

import "git.sr.ht/~mr_mattr/slowmonster/internal/auth"

// Authenticator handles user authentication.
type Authenticator interface {
	Login(username, password, privateKeyFile string) (auth.Session, error)
}

// Server represents the gRPC server
type Server struct {
	// TODO is it ok to just store the key contents here?
	PrivateKeyFile string
	Auth           Authenticator
}
