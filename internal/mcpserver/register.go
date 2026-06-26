package mcpserver

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"git.sr.ht/~mr_mattr/slowmonster/slowmo/client"
)

// getSessionFunc obtains the per-request slowmo Session from the context.
type getSessionFunc = func(ctx context.Context) (*client.Session, error)

// RegisterAll registers every MCP tool on the given server. getSession is
// called from each tool handler to obtain the per-request slowmo Session
// that was attached to the request context by the auth middleware.
func RegisterAll(s *mcp.Server, getSession func(ctx context.Context) (*client.Session, error)) {
	registerUserTools(s, getSession)
	registerTicketTools(s, getSession)
	registerTimeTools(s, getSession)
	registerAmountTools(s, getSession)
	registerReportTools(s, getSession)
}
