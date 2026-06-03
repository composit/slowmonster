package mcpserver

import (
	"errors"
	"fmt"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// Error is the MCP-side error returned by tool handlers. The SDK
// surfaces Code in the tool error payload and Message in human-facing
// content.
type Error struct {
	Code    string
	Message string
}

// Error implements the error interface.
func (e *Error) Error() string {
	return fmt.Sprintf("%s: %s", e.Code, e.Message)
}

// GRPCStatusToMCPError converts an error returned by a gRPC call into an
// *Error suitable for surfacing in an MCP tool result. nil maps to nil.
// Non-gRPC errors map to "internal".
func GRPCStatusToMCPError(err error) error {
	if err == nil {
		return nil
	}

	st, ok := status.FromError(err)
	if !ok {
		return &Error{Code: "internal", Message: err.Error()}
	}

	switch st.Code() {
	case codes.NotFound:
		return &Error{Code: "not_found", Message: st.Message()}
	case codes.InvalidArgument:
		return &Error{Code: "invalid_input", Message: st.Message()}
	case codes.Unimplemented:
		return &Error{Code: "unimplemented", Message: st.Message()}
	case codes.Unauthenticated:
		return &Error{Code: "unauthenticated", Message: st.Message()}
	case codes.PermissionDenied:
		return &Error{Code: "permission_denied", Message: st.Message()}
	case codes.AlreadyExists:
		return &Error{Code: "already_exists", Message: st.Message()}
	default:
		return &Error{Code: "internal", Message: st.Message()}
	}
}

// asMCPError returns the *Error embedded in err, or nil if err is not an *Error.
func asMCPError(err error) *Error {
	var e *Error
	if errors.As(err, &e) {
		return e
	}
	return nil
}
