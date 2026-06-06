package mcpserver_test

import (
	"errors"
	"strings"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"git.sr.ht/~mr_mattr/slowmonster/internal/mcpserver"
)

var errRandomPlain = errors.New("random plain error")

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
		{"non-grpc", errRandomPlain, "internal", "random plain error"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := mcpserver.GRPCStatusToMCPError(tc.in)
			if tc.in == nil {
				if got != nil {
					t.Fatalf("nil input must produce nil output, got %v", got)
				}

				return
			}

			if got == nil {
				t.Fatalf("non-nil input must produce non-nil output")
			}

			var mcpErr *mcpserver.Error
			if !errors.As(got, &mcpErr) {
				t.Fatalf("returned error is not *Error: %T", got)
			}

			if mcpErr.Code != tc.wantCode {
				t.Fatalf("code = %q, want %q", mcpErr.Code, tc.wantCode)
			}

			if tc.wantMatch != "" && !strings.Contains(mcpErr.Message, tc.wantMatch) {
				t.Fatalf("message %q did not contain %q", mcpErr.Message, tc.wantMatch)
			}
		})
	}
}
