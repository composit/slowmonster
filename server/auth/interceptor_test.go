package auth

import (
	"context"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

func TestIsAuthRoute(t *testing.T) {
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
			result := isAuthRoute(tt.route)
			if result != tt.expected {
				t.Errorf("isAuthRoute(%s) = %v, want %v", tt.route, result, tt.expected)
			}
		})
	}
}

func TestUnaryInterceptor(t *testing.T) {
	// Mock handler that returns success
	mockHandler := func(ctx context.Context, req interface{}) (interface{}, error) {
		return "success", nil
	}

	tests := []struct {
		name          string
		setupContext  func() context.Context
		method        string
		expectedError bool
		expectedCode  codes.Code
	}{
		{
			name: "no auth required route",
			setupContext: func() context.Context {
				return context.Background()
			},
			method:        "/api.SessionServ/Create",
			expectedError: false,
		},
		{
			name: "protected route without metadata",
			setupContext: func() context.Context {
				return context.Background()
			},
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

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := tt.setupContext()
			info := &grpc.UnaryServerInfo{
				FullMethod: tt.method,
			}

			result, err := UnaryInterceptor(ctx, "request", info, mockHandler)

			if tt.expectedError && err == nil {
				t.Error("Expected error but got none")
			}
			if !tt.expectedError && err != nil {
				t.Errorf("Unexpected error: %v", err)
			}
			if tt.expectedError && tt.expectedCode != codes.Unknown {
				if s, ok := status.FromError(err); ok {
					if s.Code() != tt.expectedCode {
						t.Errorf("Expected code %v, got %v", tt.expectedCode, s.Code())
					}
				}
			}
			if !tt.expectedError && result != "success" {
				t.Errorf("Expected result 'success', got %v", result)
			}
		})
	}
}

// Mock ServerStream for testing
type mockServerStream struct {
	grpc.ServerStream
	ctx context.Context
}

func (m *mockServerStream) Context() context.Context {
	return m.ctx
}

func TestStreamInterceptor(t *testing.T) {
	// Mock handler that returns success
	mockHandler := func(srv interface{}, stream grpc.ServerStream) error {
		return nil
	}

	tests := []struct {
		name          string
		setupContext  func() context.Context
		method        string
		expectedError bool
	}{
		{
			name: "no auth required route",
			setupContext: func() context.Context {
				return context.Background()
			},
			method:        "/api.SessionServ/Create",
			expectedError: false,
		},
		{
			name: "protected route without metadata",
			setupContext: func() context.Context {
				return context.Background()
			},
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
			ctx := tt.setupContext()
			stream := &mockServerStream{ctx: ctx}
			info := &grpc.StreamServerInfo{
				FullMethod: tt.method,
			}

			err := StreamInterceptor(nil, stream, info, mockHandler)

			if tt.expectedError && err == nil {
				t.Error("Expected error but got none")
			}
			if !tt.expectedError && err != nil {
				t.Errorf("Unexpected error: %v", err)
			}
		})
	}
}

func TestServerStreamWrapper(t *testing.T) {
	originalCtx := context.Background()
	newCtx := context.WithValue(originalCtx, "key", "value")
	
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
	if val := wrapper.Context().Value("key"); val != "value" {
		t.Errorf("Expected context value 'value', got %v", val)
	}
}

func TestAuthenticateEdgeCases(t *testing.T) {
	t.Run("context without metadata", func(t *testing.T) {
		ctx := context.Background()
		_, err := authenticate(ctx)
		if err == nil {
			t.Error("Expected error for context without metadata")
		}
	})
	
	t.Run("metadata without token", func(t *testing.T) {
		md := metadata.New(map[string]string{"other": "value"})
		ctx := metadata.NewIncomingContext(context.Background(), md)
		_, err := authenticate(ctx)
		if err == nil {
			t.Error("Expected error for metadata without token")
		}
	})
	
	t.Run("empty token array", func(t *testing.T) {
		md := metadata.MD{
			"token": []string{},
		}
		ctx := metadata.NewIncomingContext(context.Background(), md)
		_, err := authenticate(ctx)
		if err == nil {
			t.Error("Expected error for empty token array")
		}
	})
}