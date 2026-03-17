// Package client provides gRPC client functionality for communicating with the slowmonster API.
package client

import (
	"context"
	"crypto/tls"
	"fmt"
	"log/slog"
	"os"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
)

// Session represents a session with the API endpoint
type Session struct {
	Conn      *grpc.ClientConn
	TokenFile string
}

// NewSession opens a connection to the API and returns a populated session
func NewSession(baseURL string, port int, tokenFile string, insecureConn bool) (*Session, error) {
	s := &Session{
		TokenFile: tokenFile,
	}

	opts := []grpc.DialOption{
		grpc.WithUnaryInterceptor(s.UnaryInterceptor),
		grpc.WithStreamInterceptor(s.StreamInterceptor),
	}

	if insecureConn {
		opts = append(opts, grpc.WithTransportCredentials(insecure.NewCredentials()))
	} else {
		opts = append(opts, grpc.WithTransportCredentials(credentials.NewTLS(&tls.Config{})))
	}

	var err error

	s.Conn, err = grpc.NewClient(fmt.Sprintf("%s:%d", baseURL, port), opts...)
	if err != nil {
		return &Session{}, fmt.Errorf("failed to dial server: %w", err)
	}

	return s, nil
}

// CloseConn closes the client connection to the API
func (s *Session) CloseConn() error {
	if s == nil || s.Conn == nil {
		return nil
	}

	if err := s.Conn.Close(); err != nil {
		return fmt.Errorf("error closing API connection: %w", err)
	}

	return nil
}

// SetToken sets the auth token in a context
func (s *Session) SetToken(ctx context.Context) (context.Context, error) {
	token, err := os.ReadFile(s.TokenFile)
	if err != nil {
		// return original context in case of error
		return ctx, fmt.Errorf("failed to read token file: %w", err)
	}

	md := metadata.Pairs("token", string(token))

	return metadata.NewOutgoingContext(ctx, md), nil
}

// UnaryInterceptor adds the authentication token to the unary request
func (s *Session) UnaryInterceptor(
	ctx context.Context,
	method string,
	req interface{},
	reply interface{},
	cc *grpc.ClientConn,
	invoker grpc.UnaryInvoker,
	opts ...grpc.CallOption,
) error {
	t, err := s.SetToken(ctx)
	if err != nil {
		slog.Warn("error setting auth token, no token set in request", "error", err)
	}

	return invoker(t, method, req, reply, cc, opts...)
}

// StreamInterceptor adds the authentication token to the streaming request
//
//nolint:ireturn // required by gRPC streamer interface
func (s *Session) StreamInterceptor(
	ctx context.Context,
	desc *grpc.StreamDesc,
	cc *grpc.ClientConn,
	method string,
	streamer grpc.Streamer,
	opts ...grpc.CallOption,
) (grpc.ClientStream, error) {
	t, err := s.SetToken(ctx)
	if err != nil {
		//nolint:godox // known improvement
		// TODO don't show an error in certain circumstances, for example:
		// when they haven't logged in yet and there's no tokenfile
		slog.Warn("error setting auth token, no token set in request", "error", err)
	}

	return streamer(t, desc, cc, method, opts...)
}
