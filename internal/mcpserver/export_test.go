package mcpserver

import (
	"context"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"google.golang.org/grpc"

	"git.sr.ht/~mr_mattr/slowmonster/api"
)

// MergeTicketUpdate exposes mergeTicketUpdate for external tests.
func MergeTicketUpdate(existing *api.Ticket, in *UpdateTicketInput) error {
	return mergeTicketUpdate(existing, in)
}

// UpdateTicketInputSchema exposes updateTicketInputSchema for external tests.
func UpdateTicketInputSchema() *jsonschema.Schema { return updateTicketInputSchema() }

// FilterTickets exposes filterTickets for external tests.
func FilterTickets(in []*api.Ticket, includeCompleted, includeClosed bool, priority *int64) []TicketListItem {
	return filterTickets(in, includeCompleted, includeClosed, priority)
}

// FormatTicketList exposes formatTicketList for external tests.
func FormatTicketList(items []TicketListItem) string { return formatTicketList(items) }

// FormatTicketDetail exposes formatTicketDetail for external tests.
func FormatTicketDetail(d *TicketDTO) string { return formatTicketDetail(d) }

// TicketToDTO exposes ticketToDTO for external tests.
func TicketToDTO(t *api.Ticket) TicketDTO { return ticketToDTO(t) }

// RegisterTicketTools exposes registerTicketTools for external tests.
func RegisterTicketTools(s *mcp.Server, getSession getSessionFunc) {
	registerTicketTools(s, getSession)
}

// ParseRFC3339 exposes parseRFC3339 for external tests.
func ParseRFC3339(s string) (int64, error) { return parseRFC3339(s) }

// FormatUnixNano exposes formatUnixNano for external tests.
func FormatUnixNano(ns int64) string { return formatUnixNano(ns) }

// ForwardBearerUnary exposes forwardBearerUnary for external tests.
func ForwardBearerUnary(ctx context.Context, method string, req, reply any, cc *grpc.ClientConn, invoker grpc.UnaryInvoker, opts ...grpc.CallOption) error {
	return forwardBearerUnary(ctx, method, req, reply, cc, invoker, opts...)
}

// ContextWithBearer returns ctx with tok attached as the forwardable bearer token.
func ContextWithBearer(ctx context.Context, tok string) context.Context {
	return context.WithValue(ctx, bearerCtxKey{}, tok)
}

// ContextWithClaims returns ctx with Claims containing the given space-separated scopes.
func ContextWithClaims(ctx context.Context, scope string) context.Context {
	return context.WithValue(ctx, claimsCtxKey{}, Claims{Scope: scope})
}

// FindTicketsHandler exposes findTicketsHandler for external tests.
func FindTicketsHandler(getSession getSessionFunc) func(context.Context, *mcp.CallToolRequest, FindTicketsInput) (*mcp.CallToolResult, FindTicketsOutput, error) {
	return findTicketsHandler(getSession)
}

// RegisterReportTools exposes registerReportTools for external tests.
func RegisterReportTools(s *mcp.Server, getSession getSessionFunc) {
	registerReportTools(s, getSession)
}

// ReportToDTO exposes reportToDTO for external tests.
func ReportToDTO(r *api.Report) ReportDTO { return reportToDTO(r) }

// ExecutedToDTO exposes executedToDTO for external tests.
func ExecutedToDTO(e *api.ExecutedReport) ExecutedReportDTO { return executedToDTO(e) }

// FormatRunReports exposes formatRunReports for external tests.
func FormatRunReports(reports []ExecutedReportDTO) string { return formatRunReports(reports) }

// StructuralSubset exposes structuralSubset for external tests.
func StructuralSubset(all []*api.Ticket, parentID string, rootsOnly, descendants bool) ([]*api.Ticket, error) {
	return structuralSubset(all, parentID, rootsOnly, descendants)
}

// BuildListResult exposes buildListResult for external tests.
func BuildListResult(all []*api.Ticket, in ListTicketsInput) (*mcp.CallToolResult, ListTicketsOutput, error) {
	return buildListResult(all, in)
}

// DirectChildren exposes directChildren for external tests.
func DirectChildren(all []*api.Ticket, id string) []TicketRef { return directChildren(all, id) }

// AncestorChain exposes ancestorChain for external tests.
func AncestorChain(all []*api.Ticket, id string) []TicketRef { return ancestorChain(all, id) }

// BuildGetResult exposes buildGetResult for external tests.
func BuildGetResult(all []*api.Ticket, id string) (*mcp.CallToolResult, GetTicketOutput, error) {
	return buildGetResult(all, id)
}

// ReparentTicketsInputSchema exposes reparentTicketsInputSchema for external tests.
func ReparentTicketsInputSchema() *jsonschema.Schema { return reparentTicketsInputSchema() }

// ReparentResult exposes reparentResult for external tests.
func ReparentResult(moved []*api.Ticket) (*mcp.CallToolResult, ReparentTicketsOutput) {
	return reparentResult(moved)
}
