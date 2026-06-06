package mcpserver

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"

	"git.sr.ht/~mr_mattr/slowmonster/slowmo/client"
)

// claimsCtxKey is the unexported type used for the claims context key.
type claimsCtxKey struct{}

// sessionCtxKey is the unexported type used for the session context key.
type sessionCtxKey struct{}

// bearerCtxKey is the unexported type used to stash the raw bearer token on the
// request context so the conn-level gRPC interceptors can forward it.
type bearerCtxKey struct{}

const (
	// readHeaderTimeout bounds how long the server waits for request headers.
	readHeaderTimeout = 10 * time.Second
	// shutdownTimeout bounds graceful shutdown.
	shutdownTimeout = 5 * time.Second
)

var errNoSession = errors.New("no session on context (unauthenticated?)")

// Server bundles the long-lived state.
type Server struct {
	validator *Validator
	mcpSrv    *mcp.Server
	grpcConn  *grpc.ClientConn
	httpSrv   *http.Server
	cfg       Config
}

// New constructs a Server; caller must call Start and Stop.
func New(cfg Config) (*Server, error) { //nolint:gocritic // cfg is part of the exported API; keep value parameter
	conn, err := dialGRPC(&cfg)
	if err != nil {
		return nil, fmt.Errorf("dial grpc: %w", err)
	}

	v := NewValidator(ValidatorConfig{
		ExpectedIssuer:   cfg.ASIssuer,
		ExpectedAudience: cfg.PublicURL,
		JWKSURL:          cfg.JWKSURL,
	})

	mcpSrv := mcp.NewServer(&mcp.Implementation{
		Name:    "slowmonster",
		Version: "v0.1.0",
	}, nil)

	s := &Server{
		cfg:       cfg,
		validator: v,
		mcpSrv:    mcpSrv,
		grpcConn:  conn,
	}

	RegisterAll(mcpSrv, s.sessionFromContext)

	mux := http.NewServeMux()
	mux.Handle("GET /.well-known/oauth-protected-resource", resourceMetaHandler(&cfg))
	mux.Handle("/mcp", s.authMiddleware(s.mcpHandler()))

	s.httpSrv = &http.Server{
		Addr:              cfg.Listen,
		Handler:           mux,
		ReadHeaderTimeout: readHeaderTimeout,
	}

	return s, nil
}

// Start blocks until the server stops.
func (s *Server) Start(ctx context.Context) error {
	slog.InfoContext(ctx, "mcp server listening", "addr", s.cfg.Listen)

	if s.cfg.TLSCert != "" && s.cfg.TLSKey != "" {
		err := s.httpSrv.ListenAndServeTLS(s.cfg.TLSCert, s.cfg.TLSKey)
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			return fmt.Errorf("https serve: %w", err)
		}

		return nil
	}

	err := s.httpSrv.ListenAndServe()
	if err != nil && !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("http serve: %w", err)
	}

	return nil
}

// Stop performs graceful shutdown.
func (s *Server) Stop(ctx context.Context) error {
	shutdownCtx, cancel := context.WithTimeout(ctx, shutdownTimeout)
	defer cancel()

	if err := s.httpSrv.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("http shutdown: %w", err)
	}

	if err := s.grpcConn.Close(); err != nil {
		return fmt.Errorf("grpc close: %w", err)
	}

	return nil
}

// forwardBearerUnary is a gRPC unary client interceptor that reads the bearer
// token from the request context (placed there by authMiddleware) and attaches
// it as the "token" outgoing metadata header.
func forwardBearerUnary(ctx context.Context, method string, req, reply any, cc *grpc.ClientConn, invoker grpc.UnaryInvoker, opts ...grpc.CallOption) error {
	if tok, ok := ctx.Value(bearerCtxKey{}).(string); ok && tok != "" {
		ctx = metadata.AppendToOutgoingContext(ctx, "token", tok)
	}

	return invoker(ctx, method, req, reply, cc, opts...)
}

// forwardBearerStream is a gRPC stream client interceptor that reads the bearer
// token from the request context and attaches it as the "token" outgoing
// metadata header.
//
//nolint:ireturn // signature is fixed by grpc.StreamClientInterceptor
func forwardBearerStream(ctx context.Context, desc *grpc.StreamDesc, cc *grpc.ClientConn, method string, streamer grpc.Streamer, opts ...grpc.CallOption) (grpc.ClientStream, error) {
	if tok, ok := ctx.Value(bearerCtxKey{}).(string); ok && tok != "" {
		ctx = metadata.AppendToOutgoingContext(ctx, "token", tok)
	}

	return streamer(ctx, desc, cc, method, opts...)
}

func dialGRPC(cfg *Config) (*grpc.ClientConn, error) {
	target := fmt.Sprintf("%s:%d", cfg.GRPCHost, cfg.GRPCPort)

	opts := []grpc.DialOption{
		grpc.WithUnaryInterceptor(forwardBearerUnary),
		grpc.WithStreamInterceptor(forwardBearerStream),
	}
	if cfg.GRPCSkipTLS {
		opts = append(opts, grpc.WithTransportCredentials(insecure.NewCredentials()))
	} else {
		opts = append(opts, grpc.WithTransportCredentials(credentials.NewTLS(&tls.Config{})))
	}

	conn, err := grpc.NewClient(target, opts...)
	if err != nil {
		return nil, fmt.Errorf("grpc new client: %w", err)
	}

	return conn, nil
}

// authMiddleware extracts and validates the bearer; rejects with proper
// WWW-Authenticate header on failure so MCP clients can discover the AS.
func (s *Server) authMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw := r.Header.Get("Authorization")
		if !strings.HasPrefix(raw, "Bearer ") {
			s.unauthorized(w)

			return
		}

		tok := strings.TrimPrefix(raw, "Bearer ")

		claims, err := s.validator.Validate(r.Context(), tok)
		if err != nil {
			slog.WarnContext(r.Context(), "bearer validation failed", "error", err)
			s.unauthorized(w)

			return
		}

		// Build a per-request session whose Conn is the shared one. The bearer
		// is attached by forwardBearerUnary/Stream, which read it off the context.
		sess := &client.Session{Conn: s.grpcConn}
		client.AttachClients(sess, s.grpcConn)

		ctx := context.WithValue(r.Context(), bearerCtxKey{}, tok)
		ctx = context.WithValue(ctx, claimsCtxKey{}, claims)
		ctx = context.WithValue(ctx, sessionCtxKey{}, sess)

		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func (s *Server) unauthorized(w http.ResponseWriter) {
	w.Header().Set("WWW-Authenticate", fmt.Sprintf(
		`Bearer realm="slowmonster-mcp", error="invalid_token", resource_metadata=%q`,
		strings.TrimRight(s.cfg.PublicURL, "/")+"/.well-known/oauth-protected-resource",
	))
	http.Error(w, "unauthorized", http.StatusUnauthorized)
}

func (s *Server) mcpHandler() http.Handler {
	return mcp.NewStreamableHTTPHandler(func(_ *http.Request) *mcp.Server {
		return s.mcpSrv
	}, nil)
}

// sessionFromContext is the function tools call to grab the per-request session.
func (s *Server) sessionFromContext(ctx context.Context) (*client.Session, error) {
	sess, ok := ctx.Value(sessionCtxKey{}).(*client.Session)
	if !ok || sess == nil {
		return nil, errNoSession
	}

	return sess, nil
}

// claimsFromContext returns the validated Claims on the request context.
func claimsFromContext(ctx context.Context) (Claims, bool) {
	c, ok := ctx.Value(claimsCtxKey{}).(Claims)

	return c, ok
}
