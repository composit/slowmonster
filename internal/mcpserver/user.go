package mcpserver

import (
	"context"
	"fmt"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"git.sr.ht/~mr_mattr/slowmonster/slowmo/client"
)

// GetCurrentUserInput is empty — the tool takes no parameters.
type GetCurrentUserInput struct{}

// GetCurrentUserOutput is what the AI client receives.
type GetCurrentUserOutput struct {
	UserID   string `json:"user_id"   jsonschema:"the authenticated user's UUID"`
	Username string `json:"username"  jsonschema:"the authenticated user's username"`
	Timezone string `json:"timezone"  jsonschema:"IANA timezone, empty if not set"`
}

// registerUserTools registers get_current_user.
func registerUserTools(s *mcp.Server, getSession func(ctx context.Context) (*client.Session, error)) {
	mcp.AddTool(s, &mcp.Tool{
		Name:        "get_current_user",
		Description: "Return the authenticated user's UUID, username, and timezone. Call this once at session start to resolve relative times like '8 this morning' against the user's TZ.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true},
	}, func(ctx context.Context, _ *mcp.CallToolRequest, _ GetCurrentUserInput) (*mcp.CallToolResult, GetCurrentUserOutput, error) {
		claims, ok := claimsFromContext(ctx)
		if !ok {
			return nil, GetCurrentUserOutput{}, &Error{Code: "unauthenticated", Message: "no claims"}
		}

		if !claims.HasScope("slowmo.read") {
			return nil, GetCurrentUserOutput{}, &Error{Code: "permission_denied", Message: "scope slowmo.read required"}
		}

		sess, err := getSession(ctx)
		if err != nil {
			return nil, GetCurrentUserOutput{}, &Error{Code: "internal", Message: err.Error()}
		}

		u, err := sess.GetCurrentUser(ctx)
		if err != nil {
			return nil, GetCurrentUserOutput{}, GRPCStatusToMCPError(err)
		}

		out := GetCurrentUserOutput{
			UserID:   u.GetId(),
			Username: u.GetUsername(),
			Timezone: u.GetTimezone(),
		}

		return &mcp.CallToolResult{
			Content: []mcp.Content{
				&mcp.TextContent{Text: fmt.Sprintf("Authenticated as %s (timezone: %s)", u.GetUsername(), u.GetTimezone())},
			},
		}, out, nil
	})
}
