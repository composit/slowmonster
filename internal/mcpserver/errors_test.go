package mcpserver

import (
	"errors"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestGRPCStatusToMCPError(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name      string
		in        error
		wantCode  string
		wantMatch string // substring of returned error message
	}{
		{"nil", nil, "", ""},
		{"NotFound", status.Error(codes.NotFound, "ticket abc not found"), "not_found", "ticket abc not found"},
		{"InvalidArgument", status.Error(codes.InvalidArgument, "bad uuid"), "invalid_input", "bad uuid"},
		{"Unimplemented", status.Error(codes.Unimplemented, "DeleteTicket"), "unimplemented", "DeleteTicket"},
		{"Unauthenticated", status.Error(codes.Unauthenticated, "expired"), "unauthenticated", "expired"},
		{"PermissionDenied", status.Error(codes.PermissionDenied, "scope missing"), "permission_denied", "scope missing"},
		{"Internal", status.Error(codes.Internal, "db down"), "internal", "db down"},
		{"non-grpc", errors.New("random plain error"), "internal", "random plain error"},
	}

	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := GRPCStatusToMCPError(tc.in)
			if tc.in == nil {
				if got != nil {
					t.Fatalf("nil input must produce nil output, got %v", got)
				}
				return
			}

			if got == nil {
				t.Fatalf("non-nil input must produce non-nil output")
			}

			var mcpErr *Error
			if !errors.As(got, &mcpErr) {
				t.Fatalf("returned error is not *Error: %T", got)
			}

			if mcpErr.Code != tc.wantCode {
				t.Fatalf("code = %q, want %q", mcpErr.Code, tc.wantCode)
			}

			if tc.wantMatch != "" && !contains(mcpErr.Message, tc.wantMatch) {
				t.Fatalf("message %q did not contain %q", mcpErr.Message, tc.wantMatch)
			}
		})
	}
}

func contains(s, sub string) bool {
	return len(s) >= len(sub) && (s == sub || (len(s) > 0 && (indexOf(s, sub) >= 0)))
}

func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}
