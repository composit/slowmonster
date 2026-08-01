package auth //nolint:testpackage // tests need access to unexported authenticate and isAuthRoute

import (
	"context"
	"strings"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

func TestIsAuthRoute(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		route    string
		expected bool
	}{
		{
			name:     "create session route",
			route:    "/api.SessionServ/Create",
			expected: false,
		},
		{
			name:     "create user route",
			route:    "/api.UserServ/CreateUser",
			expected: false,
		},
		{
			name:     "get version route",
			route:    "/api.VersionServ/GetVersion",
			expected: false,
		},
		{
			name:     "grpc health check route",
			route:    "/grpc.health.v1.Health/Check",
			expected: false,
		},
		{
			name:     "protected route",
			route:    "/api.TicketServ/GetTickets",
			expected: true,
		},
		{
			name:     "another protected route",
			route:    "/api.TimeServ/CreateTime",
			expected: true,
		},
		{
			name:     "empty route",
			route:    "",
			expected: true,
		},
		{
			name:     "partial match should be protected",
			route:    "/api.SessionServ/CreateSomething",
			expected: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			result := isAuthRoute(tt.route)
			if result != tt.expected {
				t.Errorf("isAuthRoute(%s) = %v, want %v", tt.route, result, tt.expected)
			}
		})
	}
}

type unaryTestCase struct {
	name          string
	setupContext  func() context.Context
	method        string
	expectedError bool
	expectedCode  codes.Code
}

func unaryInterceptorTestCases() []unaryTestCase {
	return []unaryTestCase{
		{
			name:          "no auth required route",
			setupContext:  context.Background,
			method:        "/api.SessionServ/Create",
			expectedError: false,
		},
		{
			name:          "protected route without metadata",
			setupContext:  context.Background,
			method:        "/api.TicketServ/GetTickets",
			expectedError: true,
			expectedCode:  codes.Unauthenticated,
		},
		{
			name: "protected route with empty metadata",
			setupContext: func() context.Context {
				md := metadata.New(map[string]string{})

				return metadata.NewIncomingContext(context.Background(), md)
			},
			method:        "/api.TicketServ/GetTickets",
			expectedError: true,
			expectedCode:  codes.Unauthenticated,
		},
		{
			name: "protected route with invalid token",
			setupContext: func() context.Context {
				md := metadata.New(map[string]string{"token": "invalid-token"})

				return metadata.NewIncomingContext(context.Background(), md)
			},
			method:        "/api.TicketServ/GetTickets",
			expectedError: true,
		},
		{
			name: "protected route with multiple tokens",
			setupContext: func() context.Context {
				md := metadata.MD{
					"token": []string{"token1", "token2"},
				}

				return metadata.NewIncomingContext(context.Background(), md)
			},
			method:        "/api.TicketServ/GetTickets",
			expectedError: true,
			expectedCode:  codes.Unauthenticated,
		},
	}
}

func newTestInterceptor() *Interceptor {
	return &Interceptor{PublicKeyFile: "/nonexistent/test.pub"}
}

func TestUnaryInterceptor(t *testing.T) {
	t.Parallel()

	interceptor := newTestInterceptor()

	// Mock handler that returns success
	mockHandler := func(_ context.Context, _ any) (any, error) {
		return "success", nil
	}

	for _, tt := range unaryInterceptorTestCases() {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			ctx := tt.setupContext()
			info := &grpc.UnaryServerInfo{
				FullMethod: tt.method,
			}

			result, err := interceptor.Unary(ctx, "request", info, mockHandler)
			assertUnaryError(t, tt, err)

			if !tt.expectedError {
				assertUnarySuccess(t, result)
			}
		})
	}
}

func assertUnaryError(t *testing.T, tt unaryTestCase, err error) {
	t.Helper()

	if tt.expectedError && err == nil {
		t.Error("Expected error but got none")
	}

	if !tt.expectedError && err != nil {
		t.Errorf("Unexpected error: %v", err)
	}

	if tt.expectedError && tt.expectedCode != codes.Unknown {
		if statusErr, ok := status.FromError(err); ok {
			if statusErr.Code() != tt.expectedCode {
				t.Errorf("Expected code %v, got %v", tt.expectedCode, statusErr.Code())
			}
		}
	}
}

func assertUnarySuccess(t *testing.T, result any) {
	t.Helper()

	if result != "success" {
		t.Errorf("Expected result 'success', got %v", result)
	}
}

// Mock ServerStream for testing.
type mockServerStream struct {
	grpc.ServerStream

	ctx context.Context //nolint:containedctx // required for mock to implement ServerStream interface
}

func (m *mockServerStream) Context() context.Context {
	return m.ctx
}

func TestStreamInterceptor(t *testing.T) {
	t.Parallel()

	interceptor := newTestInterceptor()

	// Mock handler that returns success
	mockHandler := func(_ any, _ grpc.ServerStream) error {
		return nil
	}

	tests := []struct {
		name          string
		setupContext  func() context.Context
		method        string
		expectedError bool
	}{
		{
			name:          "no auth required route",
			setupContext:  context.Background,
			method:        "/api.SessionServ/Create",
			expectedError: false,
		},
		{
			name:          "protected route without metadata",
			setupContext:  context.Background,
			method:        "/api.TicketServ/GetTickets",
			expectedError: true,
		},
		{
			name: "protected route with empty metadata",
			setupContext: func() context.Context {
				md := metadata.New(map[string]string{})

				return metadata.NewIncomingContext(context.Background(), md)
			},
			method:        "/api.TimeServ/GetTimes",
			expectedError: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			ctx := tt.setupContext()
			stream := &mockServerStream{ctx: ctx}
			info := &grpc.StreamServerInfo{
				FullMethod: tt.method,
			}

			err := interceptor.Stream(nil, stream, info, mockHandler)

			if tt.expectedError && err == nil {
				t.Error("Expected error but got none")
			}

			if !tt.expectedError && err != nil {
				t.Errorf("Unexpected error: %v", err)
			}
		})
	}
}

type contextKey string

func TestServerStreamWrapper(t *testing.T) {
	t.Parallel()

	originalCtx := context.Background()
	key := contextKey("key")
	newCtx := context.WithValue(originalCtx, key, "value")

	mockStream := &mockServerStream{ctx: originalCtx}
	wrapper := serverStreamWrapper{
		ServerStream: mockStream,
		ctx:          newCtx,
	}

	// Test that wrapper returns the new context
	if wrapper.Context() != newCtx {
		t.Error("Expected wrapper to return the new context")
	}

	// Verify the context has the expected value
	if val := wrapper.Context().Value(key); val != "value" {
		t.Errorf("Expected context value 'value', got %v", val)
	}
}

func TestAuthenticateEdgeCases(t *testing.T) {
	t.Parallel()

	interceptor := newTestInterceptor()

	t.Run("context without metadata", func(t *testing.T) {
		t.Parallel()

		ctx := context.Background()

		_, err := interceptor.authenticate(ctx)
		if err == nil {
			t.Error("Expected error for context without metadata")
		}
	})

	t.Run("metadata without token", func(t *testing.T) {
		t.Parallel()

		md := metadata.New(map[string]string{"other": "value"})
		ctx := metadata.NewIncomingContext(context.Background(), md)

		_, err := interceptor.authenticate(ctx)
		if err == nil {
			t.Error("Expected error for metadata without token")
		}
	})

	t.Run("empty token array", func(t *testing.T) {
		t.Parallel()

		md := metadata.MD{
			"token": []string{},
		}
		ctx := metadata.NewIncomingContext(context.Background(), md)

		_, err := interceptor.authenticate(ctx)
		if err == nil {
			t.Error("Expected error for empty token array")
		}
	})
}

func TestInterceptor_OpaqueTokenDispatched(t *testing.T) {
	t.Parallel()

	i := &Interceptor{PublicKeyFile: "/nonexistent/test.pub"}

	md := metadata.New(map[string]string{"token": "slm_fakebutprefixedright"}) //nolint:gosec // G101: test-only fake token, not a real credential
	ctx := metadata.NewIncomingContext(context.Background(), md)

	_, err := i.authenticate(ctx)
	if err == nil {
		t.Fatal("expected error; lookup of a fake hash should miss the DB")
	}

	// We expect Unauthenticated, NOT "failed to parse token" (which is what
	// the JWT path returns). This proves the dispatch worked.
	if strings.Contains(err.Error(), "failed to parse token") {
		t.Fatalf("opaque token was routed to JWT path: %v", err)
	}
}

func TestInterceptor_JWTPathStillUsedForNonOpaqueTokens(t *testing.T) {
	t.Parallel()

	i := &Interceptor{PublicKeyFile: "/nonexistent/test.pub"}

	md := metadata.New(map[string]string{"token": "not.a.real.jwt"}) //nolint:gosec // G101: test-only fake token, not a real credential
	ctx := metadata.NewIncomingContext(context.Background(), md)

	_, err := i.authenticate(ctx)
	if err == nil {
		t.Fatal("expected error")
	}

	if !strings.Contains(err.Error(), "failed to parse token") {
		t.Fatalf("non-opaque token did not hit JWT path: %v", err)
	}
}
