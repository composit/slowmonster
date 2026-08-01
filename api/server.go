// Package api provides gRPC server handlers for the slowmonster API.
package api

import (
	"context"

	"git.sr.ht/~mr_mattr/slowmonster/internal/auth"
)

// Authenticator handles user authentication.
type Authenticator interface {
	Login(ctx context.Context, username, password, privateKeyFile string) (auth.Session, error)
}

// Server represents the gRPC server.
type Server struct {
	UnimplementedAmountServServer
	UnimplementedAuthServServer
	UnimplementedInvoiceServServer
	UnimplementedReportServServer
	UnimplementedSessionServServer
	UnimplementedTicketServServer
	UnimplementedTimeServServer
	UnimplementedUserServServer
	UnimplementedVersionServServer

	Auth           Authenticator
	PrivateKeyFile string
}
