// Package client provides gRPC client functionality for communicating with the slowmonster API.
package client

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"

	"git.sr.ht/~mr_mattr/slowmonster/api"
	"git.sr.ht/~mr_mattr/slowmonster/internal/keys"
)

// Session represents a session with the API endpoint
type Session struct {
	tickets       api.TicketServClient
	times         api.TimeServClient
	amounts       api.AmountServClient
	reports       api.ReportServClient
	invoices      api.InvoiceServClient
	users         api.UserServClient
	sessions      api.SessionServClient
	authsvc       api.AuthServClient
	version       api.VersionServClient
	Conn          *grpc.ClientConn
	TokenProvider func() (string, error)
	TokenFile     string
}

// NewSession opens a connection to the API and returns a populated session
func NewSession(baseURL string, port int, tokenFile string, skipTLS bool) (*Session, error) {
	expandedTokenFile, err := expandHome(tokenFile)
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

	if skipTLS {
		opts = append(opts, grpc.WithTransportCredentials(insecure.NewCredentials()))
	} else {
		opts = append(opts, grpc.WithTransportCredentials(credentials.NewTLS(&tls.Config{})))
	}

	s.Conn, err = grpc.NewClient(fmt.Sprintf("%s:%d", normalizeAPIHost(baseURL), port), opts...)
	if err != nil {
		return &Session{}, fmt.Errorf("failed to dial server: %w", err)
	}

	s.tickets = api.NewTicketServClient(s.Conn)
	s.times = api.NewTimeServClient(s.Conn)
	s.amounts = api.NewAmountServClient(s.Conn)
	s.reports = api.NewReportServClient(s.Conn)
	s.invoices = api.NewInvoiceServClient(s.Conn)
	s.users = api.NewUserServClient(s.Conn)
	s.sessions = api.NewSessionServClient(s.Conn)
	s.authsvc = api.NewAuthServClient(s.Conn)
	s.version = api.NewVersionServClient(s.Conn)

	return s, nil
}

// AttachClients wires the gRPC sub-clients on a Session whose Conn is
// already set (e.g., when the session is constructed by hand in the MCP server).
func AttachClients(s *Session, conn *grpc.ClientConn) {
	s.tickets = api.NewTicketServClient(conn)
	s.times = api.NewTimeServClient(conn)
	s.amounts = api.NewAmountServClient(conn)
	s.reports = api.NewReportServClient(conn)
	s.invoices = api.NewInvoiceServClient(conn)
	s.users = api.NewUserServClient(conn)
	s.sessions = api.NewSessionServClient(conn)
	s.authsvc = api.NewAuthServClient(conn)
	s.version = api.NewVersionServClient(conn)
}

func normalizeAPIHost(baseURL string) string {
	u, err := url.Parse(baseURL)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return baseURL
	}

	return u.Hostname()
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
func (s *Session) StreamInterceptor( //nolint:ireturn // required by the grpc.Streamer interface
	ctx context.Context,
	desc *grpc.StreamDesc,
	cc *grpc.ClientConn,
	method string,
	streamer grpc.Streamer,
	opts ...grpc.CallOption,
) (grpc.ClientStream, error) {
	return streamer(s.setRequestMetadata(ctx), desc, cc, method, opts...)
}

func expandHome(path string) (string, error) {
	if path == "~" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("failed to get home dir: %w", err)
		}

		return home, nil
	}

	if strings.HasPrefix(path, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("failed to get home dir: %w", err)
		}

		return filepath.Join(home, path[2:]), nil
	}

	return path, nil
}

func (s *Session) setRequestMetadata(ctx context.Context) context.Context {
	reqID := keys.GenerateRequestID()

	md := metadata.Pairs(keys.RequestIDMetadataKey, reqID)

	switch {
	case s.TokenProvider != nil:
		token, err := s.TokenProvider()
		if err != nil {
			slog.WarnContext(ctx, "TokenProvider error, no token set in request", "error", err)

			break
		}

		md.Append("token", token)

	default:
		token, err := os.ReadFile(s.TokenFile)
		switch {
		case errors.Is(err, os.ErrNotExist):
			// no token file yet — expected before first login
		case err != nil:
			slog.WarnContext(ctx, "error reading auth token, no token set in request", "error", err)
		default:
			md.Append("token", string(token))
		}
	}

	return metadata.NewOutgoingContext(ctx, md)
}
