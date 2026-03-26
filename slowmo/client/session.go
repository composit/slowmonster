// Package client provides gRPC client functionality for communicating with the slowmonster API.
package client

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"log/slog"
	"os"

	homedir "github.com/mitchellh/go-homedir"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"

	"git.sr.ht/~mr_mattr/slowmonster/internal/keys"
)

// Session represents a session with the API endpoint
type Session struct {
	Conn      *grpc.ClientConn
	TokenFile string
}

// NewSession opens a connection to the API and returns a populated session
func NewSession(baseURL string, port int, tokenFile string, insecureConn bool) (*Session, error) {
	expandedTokenFile, err := homedir.Expand(tokenFile)
	if err != nil {
		return &Session{}, fmt.Errorf("failed to expand token file path: %w", err)
	}

	s := &Session{
		TokenFile: expandedTokenFile,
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

// UnaryInterceptor adds request metadata to the unary request.
func (s *Session) UnaryInterceptor(
	ctx context.Context,
	method string,
	req any,
	reply any,
	cc *grpc.ClientConn,
	invoker grpc.UnaryInvoker,
	opts ...grpc.CallOption,
) error {
	return invoker(s.setRequestMetadata(ctx), method, req, reply, cc, opts...)
}

// StreamInterceptor adds request metadata to the streaming request.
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
	return streamer(s.setRequestMetadata(ctx), desc, cc, method, opts...)
}

func (s *Session) setRequestMetadata(ctx context.Context) context.Context {
	reqID := keys.GenerateRequestID()

	md := metadata.Pairs(keys.RequestIDMetadataKey, reqID)

	token, err := os.ReadFile(s.TokenFile)

	switch {
	case errors.Is(err, os.ErrNotExist):
		// no token file yet — expected before first login
	case err != nil:
		slog.WarnContext(ctx, "error reading auth token, no token set in request", "error", err)
	default:
		md.Append("token", string(token))
	}

	return metadata.NewOutgoingContext(ctx, md)
}
