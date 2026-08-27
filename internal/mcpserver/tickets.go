package mcpserver

import (
	"context"
	"fmt"
	"reflect"
	"strings"
	"time"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"git.sr.ht/~mr_mattr/slowmonster/api"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/client"
)

// TicketDTO is the MCP-side shape of a ticket — same fields as api.Ticket
// but with timestamps as RFC3339 strings.
type TicketDTO struct {
	Priority        *int64   `json:"priority,omitempty"`
	RecurrenceCount *int64   `json:"recurrence_count,omitempty"`
	Order           *float64 `json:"order,omitempty"`
	Notes           string   `json:"notes"`
	UpdatedAt       string   `json:"updated_at"`
	ParentID        string   `json:"parent_id,omitempty"`
	StartTime       string   `json:"start_time,omitempty"`
	ID              string   `json:"id"`
	CreatedAt       string   `json:"created_at"`
	ClosedAt        string   `json:"closed_at,omitempty"`
	CompletedAt     string   `json:"completed_at,omitempty"`
	Description     string   `json:"description"`
	RecurrenceUnit  string   `json:"recurrence_unit,omitempty"`
	StartTimeAnchor string   `json:"start_time_anchor,omitempty"`
}

func ticketToDTO(t *api.Ticket) TicketDTO {
	d := TicketDTO{
		ID:              t.GetId(),
		Description:     t.GetDescription(),
		ParentID:        derefStringPtr(t.ParentId),
		Notes:           t.GetNotes(),
		CreatedAt:       formatUnixNano(t.GetCreatedAt()),
		UpdatedAt:       formatUnixNano(t.GetUpdatedAt()),
		ClosedAt:        formatUnixNano(derefInt64(t.ClosedAt)),
		StartTime:       formatUnixNano(derefInt64(t.StartTime)),
		CompletedAt:     formatUnixNano(derefInt64(t.CompletedAt)),
		RecurrenceUnit:  derefStringPtr(t.RecurrenceUnit),
		StartTimeAnchor: formatUnixNano(derefInt64(t.StartTimeAnchor)),
	}
	if t.Priority != nil {
		v := t.GetPriority()
		d.Priority = &v
	}

	if t.Order != nil {
		v := t.GetOrder()
		d.Order = &v
	}

	if t.RecurrenceCount != nil {
		v := t.GetRecurrenceCount()
		d.RecurrenceCount = &v
	}

	return d
}

// TicketListItem is the compact shape returned by list_tickets / find_tickets.
// It mirrors TicketDTO but deliberately OMITS the notes body, which can be
// hundreds of KB per ticket and would blow the result token budget across a
// full list. The full notes are available via get_ticket.
type TicketListItem struct {
	Priority    *int64   `json:"priority,omitempty"`
	Order       *float64 `json:"order,omitempty"`
	ID          string   `json:"id"`
	Description string   `json:"description"`
	ParentID    string   `json:"parent_id,omitempty"`
	StartTime   string   `json:"start_time,omitempty"`
	ClosedAt    string   `json:"closed_at,omitempty"`
	CompletedAt string   `json:"completed_at,omitempty"`
	CreatedAt   string   `json:"created_at"`
	UpdatedAt   string   `json:"updated_at"`
}

// TicketRef is a compact reference to a ticket used in hierarchy context
// (get_ticket's children and ancestors). Status is "", "closed", or "done".
type TicketRef struct {
	ID          string `json:"id"`
	Description string `json:"description"`
	Status      string `json:"status,omitempty"`
}

// ticketStatus reports the lifecycle marker for a ticket: "closed" (closed_at
// set), "done" (completed_at set), or "" for an open ticket. Closed wins over
// completed if both are somehow set.
func ticketStatus(t *api.Ticket) string {
	if t.ClosedAt != nil && t.GetClosedAt() != 0 {
		return "closed"
	}

	if t.CompletedAt != nil && t.GetCompletedAt() != 0 {
		return "done"
	}

	return ""
}

// directChildren returns the immediate children of id, all statuses, in the
// order they appear in all.
func directChildren(all []*api.Ticket, id string) []TicketRef {
	var out []TicketRef

	for _, t := range all {
		if t.ParentId != nil && t.GetParentId() == id {
			out = append(out, TicketRef{ID: t.GetId(), Description: t.GetDescription(), Status: ticketStatus(t)})
		}
	}

	return out
}

// ancestorChain returns id's ancestors ordered root -> ... -> immediate parent.
// Empty for a root ticket. The seen set is defensive against malformed cycles.
func ancestorChain(all []*api.Ticket, id string) []TicketRef {
	byID := make(map[string]*api.Ticket, len(all))
	for _, t := range all {
		byID[t.GetId()] = t
	}

	var chain []TicketRef

	seen := map[string]bool{}
	cur := byID[id]

	for cur != nil && cur.ParentId != nil {
		pid := cur.GetParentId()
		if seen[pid] {
			break
		}

		seen[pid] = true

		p := byID[pid]
		if p == nil {
			break
		}

		// Prepend so the result stays root-first.
		chain = append([]TicketRef{{ID: p.GetId(), Description: p.GetDescription(), Status: ticketStatus(p)}}, chain...)
		cur = p
	}

	return chain
}

// ticketToListItem projects a ticket into the notes-free list shape, reusing
// ticketToDTO for the timestamp/pointer conversions.
func ticketToListItem(t *api.Ticket) TicketListItem {
	d := ticketToDTO(t)

	return TicketListItem{
		ID:          d.ID,
		Description: d.Description,
		Priority:    d.Priority,
		ParentID:    d.ParentID,
		StartTime:   d.StartTime,
		Order:       d.Order,
		ClosedAt:    d.ClosedAt,
		CompletedAt: d.CompletedAt,
		CreatedAt:   d.CreatedAt,
		UpdatedAt:   d.UpdatedAt,
	}
}

// formatTicketList renders a compact, one-line-per-ticket table for the MCP
// result's Content (text) block. This is what clients that surface only
// Content — notably the Claude.ai connector — actually read; without it they
// see only the bare summary and none of the per-ticket data.
func formatTicketList(items []TicketListItem) string {
	if len(items) == 0 {
		return "0 tickets"
	}

	var b strings.Builder
	fmt.Fprintf(&b, "%d tickets\n", len(items))

	for i := range items {
		it := &items[i]

		prio := "P-"
		if it.Priority != nil {
			prio = fmt.Sprintf("P%d", *it.Priority)
		}

		if it.ParentID != "" {
			fmt.Fprintf(&b, "%s\t%s\t%s\tparent=%s\n", prio, it.ID, it.Description, it.ParentID)
		} else {
			fmt.Fprintf(&b, "%s\t%s\t%s\n", prio, it.ID, it.Description)
		}
	}

	return strings.TrimRight(b.String(), "\n")
}

// formatTicketDetail renders a single ticket (including its full notes) for
// get_ticket's Content block — the one read path where notes are surfaced.
func formatTicketDetail(d *TicketDTO) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s\n", d.Description)
	fmt.Fprintf(&b, "id: %s\n", d.ID)

	if d.Priority != nil {
		fmt.Fprintf(&b, "priority: %d\n", *d.Priority)
	}

	if d.ParentID != "" {
		fmt.Fprintf(&b, "parent_id: %s\n", d.ParentID)
	}

	if d.StartTime != "" {
		fmt.Fprintf(&b, "start_time: %s\n", d.StartTime)
	}

	if d.CompletedAt != "" {
		fmt.Fprintf(&b, "completed_at: %s\n", d.CompletedAt)
	}

	if d.ClosedAt != "" {
		fmt.Fprintf(&b, "closed_at: %s\n", d.ClosedAt)
	}

	if d.Notes != "" {
		fmt.Fprintf(&b, "notes:\n%s\n", d.Notes)
	}

	return strings.TrimRight(b.String(), "\n")
}

// formatTicketContext renders the ancestors and children sections appended to
// get_ticket's text Content. Returns "" when both are empty.
func formatTicketContext(children, ancestors []TicketRef) string {
	if len(children) == 0 && len(ancestors) == 0 {
		return ""
	}

	var b strings.Builder

	if len(ancestors) > 0 {
		b.WriteString("ancestors:\n")

		for _, a := range ancestors {
			writeTicketRefLine(&b, a)
		}
	}

	if len(children) > 0 {
		b.WriteString("children:\n")

		for _, c := range children {
			writeTicketRefLine(&b, c)
		}
	}

	return strings.TrimRight(b.String(), "\n")
}

// writeTicketRefLine renders one indented TicketRef line, appending a [status]
// marker only when the ticket is not open.
func writeTicketRefLine(b *strings.Builder, r TicketRef) {
	if r.Status != "" {
		fmt.Fprintf(b, "  %s\t%s\t[%s]\n", r.ID, r.Description, r.Status)
	} else {
		fmt.Fprintf(b, "  %s\t%s\n", r.ID, r.Description)
	}
}

func derefStringPtr(p *string) string {
	if p == nil {
		return ""
	}

	return *p
}

func derefInt64(p *int64) int64 {
	if p == nil {
		return 0
	}

	return *p
}

// ---- list_tickets ----

// ListTicketsInput is the input for list_tickets.
type ListTicketsInput struct {
	Priority         *int64 `json:"priority,omitempty"          jsonschema:"if set, return only tickets whose priority exactly equals this value"`
	ParentID         string `json:"parent_id,omitempty"         jsonschema:"if set, restrict to children of this ticket UUID (or its whole subtree when descendants=true); mutually exclusive with roots_only"`
	RootsOnly        bool   `json:"roots_only,omitempty"        jsonschema:"restrict to top-level tickets that have no parent; mutually exclusive with parent_id"`
	Descendants      bool   `json:"descendants,omitempty"       jsonschema:"with parent_id, return the whole transitive subtree instead of only direct children"`
	IncludeCompleted bool   `json:"include_completed,omitempty" jsonschema:"include completed tickets"`
	IncludeClosed    bool   `json:"include_closed,omitempty"    jsonschema:"include closed tickets"`
}

// ListTicketsOutput is the output for list_tickets.
type ListTicketsOutput struct {
	Tickets []TicketListItem `json:"tickets"`
}

// ---- find_tickets ----

// FindTicketsInput is the input for find_tickets.
type FindTicketsInput struct {
	Query string `json:"query" jsonschema:"full-text search over the description and notes of non-closed tickets; supports websearch syntax: AND/OR, quoted phrases, and -negation"`
	Limit int    `json:"limit,omitempty" jsonschema:"max results (default 10)"`
}

// FindTicketsOutput is the output for find_tickets.
type FindTicketsOutput struct {
	Tickets []TicketListItem `json:"tickets"`
}

// ---- get_ticket ----

// GetTicketInput is the input for get_ticket.
type GetTicketInput struct {
	ID string `json:"id" jsonschema:"ticket UUID"`
}

// GetTicketOutput is the output for get_ticket. Children are the ticket's direct
// children; Ancestors is the chain root -> ... -> immediate parent.
type GetTicketOutput struct {
	Ticket    TicketDTO   `json:"ticket"`
	Children  []TicketRef `json:"children"`
	Ancestors []TicketRef `json:"ancestors"`
}

// ---- create_ticket ----

// CreateTicketInput is the input for create_ticket.
type CreateTicketInput struct {
	Priority        *int64 `json:"priority,omitempty"`
	RecurrenceCount *int64 `json:"recurrence_count,omitempty"`
	Description     string `json:"description"`
	ParentID        string `json:"parent_id,omitempty"`
	StartTime       string `json:"start_time,omitempty"`
	Notes           string `json:"notes,omitempty"`
	RecurrenceUnit  string `json:"recurrence_unit,omitempty"`
	StartTimeAnchor string `json:"start_time_anchor,omitempty"`
}

// CreateTicketOutput is the output for create_ticket.
type CreateTicketOutput struct {
	Ticket TicketDTO `json:"ticket"`
}

// ---- update_ticket ----

// UpdateTicketInput is the input for update_ticket.
type UpdateTicketInput struct {
	Description     *string          `json:"description,omitempty"`
	ParentID        Nullable[string] `json:"parent_id,omitzero"`
	Priority        *int64           `json:"priority,omitempty"`
	StartTime       *string          `json:"start_time,omitempty"`
	Notes           *string          `json:"notes,omitempty"`
	RecurrenceCount *int64           `json:"recurrence_count,omitempty"`
	RecurrenceUnit  *string          `json:"recurrence_unit,omitempty"`
	ID              string           `json:"id"`
}

// UpdateTicketOutput is the output for update_ticket.
type UpdateTicketOutput struct {
	Ticket TicketDTO `json:"ticket"`
}

// ---- close_ticket, complete_ticket ----

// SimpleTicketIDInput is the input for tools that act on a ticket by id alone.
type SimpleTicketIDInput struct {
	ID string `json:"id"`
}

// ---- reorder_tickets ----

// ReorderTicketsInput is the input for reorder_tickets.
type ReorderTicketsInput struct {
	Orders []struct {
		TicketID string `json:"ticket_id"`
		Priority int64  `json:"priority"`
		Order    int64  `json:"order"`
	} `json:"orders"`
	ClearIDs []string `json:"clear_ids,omitempty"`
}

// ReorderTicketsOutput is the output for reorder_tickets.
type ReorderTicketsOutput struct {
	OK bool `json:"ok"`
}

// ---- delete_ticket ----

// DeleteTicketInput is the input for delete_ticket.
type DeleteTicketInput struct {
	ID string `json:"id"`
}

// DeleteTicketOutput is the output for delete_ticket.
type DeleteTicketOutput struct {
	OK bool `json:"ok"`
}

// ---- reparent_tickets ----

// ReparentTicketsInput is the input for reparent_tickets.
type ReparentTicketsInput struct {
	ParentID Nullable[string] `json:"parent_id,omitzero" jsonschema:"new parent UUID; null makes the tickets top-level roots"`
	IDs      []string         `json:"ids"                jsonschema:"ticket UUIDs to move (non-empty)"`
}

// ReparentTicketsOutput is the output for reparent_tickets.
type ReparentTicketsOutput struct {
	Tickets []TicketListItem `json:"tickets"`
}

// updateTicketInputSchema builds the update_ticket input schema. It overrides
// the schema for the Nullable[string] parent_id field so an explicit JSON null
// is accepted: without the override, jsonschema-go would reflect the Nullable
// struct into an object schema. Panics on failure, which can only happen at
// registration time.
func updateTicketInputSchema() *jsonschema.Schema {
	s, err := jsonschema.For[UpdateTicketInput](&jsonschema.ForOptions{
		TypeSchemas: map[reflect.Type]*jsonschema.Schema{
			reflect.TypeFor[Nullable[string]](): {Types: []string{"null", "string"}},
		},
	})
	if err != nil {
		panic(fmt.Sprintf("mcpserver: building update_ticket input schema: %v", err))
	}

	return s
}

// reparentTicketsInputSchema builds the reparent_tickets input schema, overriding
// the Nullable[string] parent_id field so an explicit JSON null is accepted.
func reparentTicketsInputSchema() *jsonschema.Schema {
	s, err := jsonschema.For[ReparentTicketsInput](&jsonschema.ForOptions{
		TypeSchemas: map[reflect.Type]*jsonschema.Schema{
			reflect.TypeFor[Nullable[string]](): {Types: []string{"null", "string"}},
		},
	})
	if err != nil {
		panic(fmt.Sprintf("mcpserver: building reparent_tickets input schema: %v", err))
	}

	return s
}

// registerTicketTools registers all ten ticket tools.
func registerTicketTools(s *mcp.Server, getSession getSessionFunc) {
	mcp.AddTool(s, &mcp.Tool{
		Name:        "list_tickets",
		Description: "List tickets for the authenticated user. By default returns only open + uncompleted tickets. Pass `priority` to return only tickets at that exact priority. Scope by hierarchy with `parent_id` (direct children, or the whole subtree with `descendants: true`) or `roots_only` (top-level tickets); `parent_id` and `roots_only` are mutually exclusive. `include_closed` / `include_completed` widen visibility. Notes are omitted from list results — fetch a ticket's notes with get_ticket.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true},
	}, listTicketsHandler(getSession))

	mcp.AddTool(s, &mcp.Tool{
		Name:        "find_tickets",
		Description: "Full-text search over description + notes of non-closed tickets. Supports websearch syntax: word stemming, AND/OR, \"quoted phrases\", and -negation; results are relevance-ranked. Returns up to `limit` matches (default 10). Notes are omitted from results to keep them small — fetch a match's notes with get_ticket.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true},
	}, findTicketsHandler(getSession))

	mcp.AddTool(s, &mcp.Tool{
		Name:        "get_ticket",
		Description: "Return a single ticket by UUID, including its full notes, its direct children, and its ancestor chain (root to immediate parent).",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true},
	}, getTicketHandler(getSession))

	mcp.AddTool(s, &mcp.Tool{
		Name:        "create_ticket",
		Description: "Create a new ticket. Returns the created Ticket including server-assigned id, created_at, updated_at.",
	}, createTicketHandler(getSession))

	mcp.AddTool(s, &mcp.Tool{
		Name:        "update_ticket",
		Description: "Partial update of a ticket. Fields not provided are left unchanged on the server. To clear a ticket's parent (make it a root/top-level ticket), set parent_id to null.",
		InputSchema: updateTicketInputSchema(),
	}, updateTicketHandler(getSession))

	mcp.AddTool(s, &mcp.Tool{
		Name:        "close_ticket",
		Description: "Close a ticket by setting closed_at = now. Distinct from delete.",
		Annotations: &mcp.ToolAnnotations{IdempotentHint: true},
	}, closeTicketHandler(getSession))

	mcp.AddTool(s, &mcp.Tool{
		Name:        "complete_ticket",
		Description: "Mark a ticket completed by setting completed_at = now.",
		Annotations: &mcp.ToolAnnotations{IdempotentHint: true},
	}, completeTicketHandler(getSession))

	mcp.AddTool(s, &mcp.Tool{
		Name:        "reorder_tickets",
		Description: "Set priority and ordering for a batch of tickets, optionally clearing priorities on others.",
		Annotations: &mcp.ToolAnnotations{IdempotentHint: true},
	}, reorderTicketsHandler(getSession))

	mcp.AddTool(s, &mcp.Tool{
		Name:        "reparent_tickets",
		Description: "Atomically move a batch of tickets under one parent. Pass `ids` (the tickets to move) and `parent_id` (the new parent UUID, or null to make them top-level roots). All-or-nothing: an unknown/unowned id or a move that would create a cycle fails the whole batch and moves nothing. Returns the moved tickets.",
		InputSchema: reparentTicketsInputSchema(),
		Annotations: &mcp.ToolAnnotations{IdempotentHint: true},
	}, reparentTicketsHandler(getSession))

	mcp.AddTool(s, &mcp.Tool{
		Name:        "delete_ticket",
		Description: "Delete a ticket. NOTE: server-side handler is currently unimplemented; this tool will return 'unimplemented' until the upstream RPC lands.",
		Annotations: &mcp.ToolAnnotations{DestructiveHint: new(true)},
	}, deleteTicketHandler(getSession))
}

// buildListResult applies structural selection then visibility/priority
// filtering to the full ticket set, producing the list_tickets result. Split
// from the handler so it is testable without a live session.
func buildListResult(all []*api.Ticket, in ListTicketsInput) (*mcp.CallToolResult, ListTicketsOutput, error) {
	subset, err := structuralSubset(all, in.ParentID, in.RootsOnly, in.Descendants)
	if err != nil {
		return nil, ListTicketsOutput{}, err
	}

	out := ListTicketsOutput{Tickets: filterTickets(subset, in.IncludeCompleted, in.IncludeClosed, in.Priority)}

	return summaryResult(formatTicketList(out.Tickets)), out, nil
}

func listTicketsHandler(getSession getSessionFunc) func(context.Context, *mcp.CallToolRequest, ListTicketsInput) (*mcp.CallToolResult, ListTicketsOutput, error) {
	return func(ctx context.Context, _ *mcp.CallToolRequest, in ListTicketsInput) (*mcp.CallToolResult, ListTicketsOutput, error) {
		if err := requireScope(ctx, "slowmo.read"); err != nil {
			return nil, ListTicketsOutput{}, err
		}

		sess, err := getSession(ctx)
		if err != nil {
			return nil, ListTicketsOutput{}, internalErr(err)
		}

		tickets, err := sess.GetTickets(ctx)
		if err != nil {
			return nil, ListTicketsOutput{}, GRPCStatusToMCPError(err)
		}

		return buildListResult(tickets, in)
	}
}

func findTicketsHandler(getSession getSessionFunc) func(context.Context, *mcp.CallToolRequest, FindTicketsInput) (*mcp.CallToolResult, FindTicketsOutput, error) {
	return func(ctx context.Context, _ *mcp.CallToolRequest, in FindTicketsInput) (*mcp.CallToolResult, FindTicketsOutput, error) {
		if err := requireScope(ctx, "slowmo.read"); err != nil {
			return nil, FindTicketsOutput{}, err
		}

		if strings.TrimSpace(in.Query) == "" {
			return nil, FindTicketsOutput{}, &Error{Code: "invalid_input", Message: "find_tickets requires a non-empty query; use list_tickets to browse all tickets"}
		}

		if in.Limit <= 0 {
			in.Limit = defaultFindLimit
		}

		sess, err := getSession(ctx)
		if err != nil {
			return nil, FindTicketsOutput{}, internalErr(err)
		}

		matched, err := sess.SearchTickets(ctx, in.Query, in.Limit)
		if err != nil {
			return nil, FindTicketsOutput{}, GRPCStatusToMCPError(err)
		}

		out := FindTicketsOutput{}
		for _, t := range matched {
			out.Tickets = append(out.Tickets, ticketToListItem(t))
		}

		return summaryResult(formatTicketList(out.Tickets)), out, nil
	}
}

// buildGetResult finds a ticket by id and assembles its detail plus hierarchy
// context (children + ancestor chain) from the full ticket set. Split from the
// handler so it is testable without a live session.
func buildGetResult(all []*api.Ticket, id string) (*mcp.CallToolResult, GetTicketOutput, error) {
	for _, t := range all {
		if t.GetId() != id {
			continue
		}

		d := ticketToDTO(t)
		children := directChildren(all, id)
		ancestors := ancestorChain(all, id)

		text := formatTicketDetail(&d)
		if extra := formatTicketContext(children, ancestors); extra != "" {
			text += "\n" + extra
		}

		return summaryResult(text), GetTicketOutput{Ticket: d, Children: children, Ancestors: ancestors}, nil
	}

	return nil, GetTicketOutput{}, &Error{Code: "not_found", Message: "no ticket with id " + id}
}

func getTicketHandler(getSession getSessionFunc) func(context.Context, *mcp.CallToolRequest, GetTicketInput) (*mcp.CallToolResult, GetTicketOutput, error) {
	return func(ctx context.Context, _ *mcp.CallToolRequest, in GetTicketInput) (*mcp.CallToolResult, GetTicketOutput, error) {
		if err := requireScope(ctx, "slowmo.read"); err != nil {
			return nil, GetTicketOutput{}, err
		}

		sess, err := getSession(ctx)
		if err != nil {
			return nil, GetTicketOutput{}, internalErr(err)
		}

		all, err := sess.GetTickets(ctx)
		if err != nil {
			return nil, GetTicketOutput{}, GRPCStatusToMCPError(err)
		}

		return buildGetResult(all, in.ID)
	}
}

func createTicketHandler(getSession getSessionFunc) func(context.Context, *mcp.CallToolRequest, CreateTicketInput) (*mcp.CallToolResult, CreateTicketOutput, error) {
	return func(ctx context.Context, _ *mcp.CallToolRequest, in CreateTicketInput) (*mcp.CallToolResult, CreateTicketOutput, error) {
		if err := requireScope(ctx, "slowmo.write"); err != nil {
			return nil, CreateTicketOutput{}, err
		}

		sess, err := getSession(ctx)
		if err != nil {
			return nil, CreateTicketOutput{}, internalErr(err)
		}

		t, err := buildTicketForCreate(&in)
		if err != nil {
			return nil, CreateTicketOutput{}, &Error{Code: "invalid_input", Message: err.Error()}
		}

		created, err := sess.CreateTicket(ctx, t)
		if err != nil {
			return nil, CreateTicketOutput{}, GRPCStatusToMCPError(err)
		}

		return summaryResult("created " + created.GetDescription()), CreateTicketOutput{Ticket: ticketToDTO(created)}, nil
	}
}

func updateTicketHandler(getSession getSessionFunc) func(context.Context, *mcp.CallToolRequest, UpdateTicketInput) (*mcp.CallToolResult, UpdateTicketOutput, error) {
	return func(ctx context.Context, _ *mcp.CallToolRequest, in UpdateTicketInput) (*mcp.CallToolResult, UpdateTicketOutput, error) {
		if err := requireScope(ctx, "slowmo.write"); err != nil {
			return nil, UpdateTicketOutput{}, err
		}

		sess, err := getSession(ctx)
		if err != nil {
			return nil, UpdateTicketOutput{}, internalErr(err)
		}

		all, err := sess.GetTickets(ctx)
		if err != nil {
			return nil, UpdateTicketOutput{}, GRPCStatusToMCPError(err)
		}

		var existing *api.Ticket

		for _, t := range all {
			if t.GetId() == in.ID {
				existing = t

				break
			}
		}

		if existing == nil {
			return nil, UpdateTicketOutput{}, &Error{Code: "not_found", Message: in.ID}
		}

		if err = mergeTicketUpdate(existing, &in); err != nil {
			return nil, UpdateTicketOutput{}, &Error{Code: "invalid_input", Message: err.Error()}
		}

		updated, err := sess.UpdateTicket(ctx, existing)
		if err != nil {
			return nil, UpdateTicketOutput{}, GRPCStatusToMCPError(err)
		}

		return summaryResult("updated " + updated.GetDescription()), UpdateTicketOutput{Ticket: ticketToDTO(updated)}, nil
	}
}

func closeTicketHandler(getSession getSessionFunc) func(context.Context, *mcp.CallToolRequest, SimpleTicketIDInput) (*mcp.CallToolResult, CreateTicketOutput, error) {
	return func(ctx context.Context, _ *mcp.CallToolRequest, in SimpleTicketIDInput) (*mcp.CallToolResult, CreateTicketOutput, error) {
		if err := requireScope(ctx, "slowmo.write"); err != nil {
			return nil, CreateTicketOutput{}, err
		}

		return setTicketTimestamp(ctx, getSession, in.ID, "closed")
	}
}

func completeTicketHandler(getSession getSessionFunc) func(context.Context, *mcp.CallToolRequest, SimpleTicketIDInput) (*mcp.CallToolResult, CreateTicketOutput, error) {
	return func(ctx context.Context, _ *mcp.CallToolRequest, in SimpleTicketIDInput) (*mcp.CallToolResult, CreateTicketOutput, error) {
		if err := requireScope(ctx, "slowmo.write"); err != nil {
			return nil, CreateTicketOutput{}, err
		}

		return setTicketTimestamp(ctx, getSession, in.ID, "completed")
	}
}

func reorderTicketsHandler(getSession getSessionFunc) func(context.Context, *mcp.CallToolRequest, ReorderTicketsInput) (*mcp.CallToolResult, ReorderTicketsOutput, error) {
	return func(ctx context.Context, _ *mcp.CallToolRequest, in ReorderTicketsInput) (*mcp.CallToolResult, ReorderTicketsOutput, error) {
		if err := requireScope(ctx, "slowmo.write"); err != nil {
			return nil, ReorderTicketsOutput{}, err
		}

		sess, err := getSession(ctx)
		if err != nil {
			return nil, ReorderTicketsOutput{}, internalErr(err)
		}

		orders := make([]client.TicketOrder, len(in.Orders))
		for i, o := range in.Orders {
			orders[i] = client.TicketOrder{TicketID: o.TicketID, Priority: o.Priority, Order: o.Order}
		}

		if err := sess.ReorderTickets(ctx, orders, in.ClearIDs); err != nil {
			return nil, ReorderTicketsOutput{}, GRPCStatusToMCPError(err)
		}

		return summaryResult(fmt.Sprintf("reordered %d", len(orders))), ReorderTicketsOutput{OK: true}, nil
	}
}

// reparentResult projects the moved tickets into the reparent_tickets result.
// Split from the handler so it is testable without a live session.
func reparentResult(moved []*api.Ticket) (*mcp.CallToolResult, ReparentTicketsOutput) {
	out := ReparentTicketsOutput{}
	for _, t := range moved {
		out.Tickets = append(out.Tickets, ticketToListItem(t))
	}

	return summaryResult(formatTicketList(out.Tickets)), out
}

func reparentTicketsHandler(getSession getSessionFunc) func(context.Context, *mcp.CallToolRequest, ReparentTicketsInput) (*mcp.CallToolResult, ReparentTicketsOutput, error) {
	return func(ctx context.Context, _ *mcp.CallToolRequest, in ReparentTicketsInput) (*mcp.CallToolResult, ReparentTicketsOutput, error) {
		if err := requireScope(ctx, "slowmo.write"); err != nil {
			return nil, ReparentTicketsOutput{}, err
		}

		if len(in.IDs) == 0 {
			return nil, ReparentTicketsOutput{}, &Error{Code: "invalid_input", Message: "ids must be non-empty"}
		}

		sess, err := getSession(ctx)
		if err != nil {
			return nil, ReparentTicketsOutput{}, internalErr(err)
		}

		var parent *string
		if in.ParentID.Present && in.ParentID.Value != nil {
			parent = in.ParentID.Value
		}

		moved, err := sess.ReparentTickets(ctx, in.IDs, parent)
		if err != nil {
			return nil, ReparentTicketsOutput{}, GRPCStatusToMCPError(err)
		}

		res, out := reparentResult(moved)

		return res, out, nil
	}
}

func deleteTicketHandler(_ getSessionFunc) func(context.Context, *mcp.CallToolRequest, DeleteTicketInput) (*mcp.CallToolResult, DeleteTicketOutput, error) {
	return func(ctx context.Context, _ *mcp.CallToolRequest, _ DeleteTicketInput) (*mcp.CallToolResult, DeleteTicketOutput, error) {
		if err := requireScope(ctx, "slowmo.write"); err != nil {
			return nil, DeleteTicketOutput{}, err
		}
		// Upstream DeleteTicket RPC is not defined; surface it honestly.
		return nil, DeleteTicketOutput{}, &Error{Code: "unimplemented", Message: "TicketServ.DeleteTicket is not implemented in the slowmonster server"}
	}
}

// defaultFindLimit is the default cap on find_tickets results.
const defaultFindLimit = 10

func summaryResult(text string) *mcp.CallToolResult {
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: text}}}
}

func internalErr(err error) *Error {
	return &Error{Code: "internal", Message: err.Error()}
}

// requireScope checks that the request's Claims include the given scope.
func requireScope(ctx context.Context, scope string) error {
	claims, ok := claimsFromContext(ctx)
	if !ok {
		return &Error{Code: "unauthenticated", Message: "no claims on context"}
	}

	if !claims.HasScope(scope) {
		return &Error{Code: "permission_denied", Message: "scope " + scope + " required"}
	}

	return nil
}

// ticketMatchesFilter reports whether t passes the list_tickets visibility and
// priority filters.
func ticketMatchesFilter(t *api.Ticket, includeCompleted, includeClosed bool, priority *int64) bool {
	if !includeClosed && t.ClosedAt != nil && t.GetClosedAt() != 0 {
		return false
	}

	if !includeCompleted && t.CompletedAt != nil && t.GetCompletedAt() != 0 {
		return false
	}

	if priority != nil && (t.Priority == nil || t.GetPriority() != *priority) {
		return false
	}

	return true
}

func filterTickets(in []*api.Ticket, includeCompleted, includeClosed bool, priority *int64) []TicketListItem {
	out := make([]TicketListItem, 0, len(in))

	for _, t := range in {
		if ticketMatchesFilter(t, includeCompleted, includeClosed, priority) {
			out = append(out, ticketToListItem(t))
		}
	}

	return out
}

// structuralSubset selects tickets by hierarchy position, before any
// visibility/priority filtering. With neither parentID nor rootsOnly it returns
// all tickets unchanged. It returns an *Error (invalid_input / not_found) on
// invalid or unresolvable input so the handler can surface it directly.
func structuralSubset(all []*api.Ticket, parentID string, rootsOnly, descendants bool) ([]*api.Ticket, error) {
	if parentID != "" && rootsOnly {
		return nil, &Error{Code: "invalid_input", Message: "parent_id and roots_only are mutually exclusive"}
	}

	if descendants && parentID == "" {
		return nil, &Error{Code: "invalid_input", Message: "descendants requires parent_id"}
	}

	if rootsOnly {
		return rootTickets(all), nil
	}

	if parentID == "" {
		return all, nil
	}

	if !ticketExists(all, parentID) {
		return nil, &Error{Code: "not_found", Message: "no ticket with id " + parentID}
	}

	if descendants {
		return descendantsOf(all, parentID), nil
	}

	return childTickets(all, parentID), nil
}

// rootTickets returns the tickets with no parent.
func rootTickets(all []*api.Ticket) []*api.Ticket {
	out := make([]*api.Ticket, 0, len(all))

	for _, t := range all {
		if t.ParentId == nil {
			out = append(out, t)
		}
	}

	return out
}

// childTickets returns the direct children of parentID.
func childTickets(all []*api.Ticket, parentID string) []*api.Ticket {
	out := make([]*api.Ticket, 0, len(all))

	for _, t := range all {
		if t.ParentId != nil && t.GetParentId() == parentID {
			out = append(out, t)
		}
	}

	return out
}

// ticketExists reports whether any ticket in all has the given id.
func ticketExists(all []*api.Ticket, id string) bool {
	for _, t := range all {
		if t.GetId() == id {
			return true
		}
	}

	return false
}

// descendantsOf returns every transitive descendant of parentID (excluding
// parentID itself). The server guarantees an acyclic hierarchy; the seen set is
// defensive against malformed data so a bad cycle cannot loop forever.
func descendantsOf(all []*api.Ticket, parentID string) []*api.Ticket {
	childrenByParent := make(map[string][]*api.Ticket)

	for _, t := range all {
		if t.ParentId != nil {
			pid := t.GetParentId()
			childrenByParent[pid] = append(childrenByParent[pid], t)
		}
	}

	var out []*api.Ticket

	seen := map[string]bool{parentID: true}
	queue := append([]*api.Ticket(nil), childrenByParent[parentID]...)

	for len(queue) > 0 {
		t := queue[0]
		queue = queue[1:]

		if seen[t.GetId()] {
			continue
		}

		seen[t.GetId()] = true
		out = append(out, t)
		queue = append(queue, childrenByParent[t.GetId()]...)
	}

	return out
}

func buildTicketForCreate(in *CreateTicketInput) (*api.Ticket, error) {
	t := &api.Ticket{
		Description:     in.Description,
		Notes:           in.Notes,
		Priority:        in.Priority,
		RecurrenceCount: in.RecurrenceCount,
	}
	if in.ParentID != "" {
		p := in.ParentID
		t.ParentId = &p
	}

	if in.RecurrenceUnit != "" {
		r := in.RecurrenceUnit
		t.RecurrenceUnit = &r
	}

	for _, p := range []struct {
		out **int64
		s   string
	}{
		{s: in.StartTime, out: &t.StartTime},
		{s: in.StartTimeAnchor, out: &t.StartTimeAnchor},
	} {
		if p.s == "" {
			continue
		}

		ns, err := parseRFC3339(p.s)
		if err != nil {
			return nil, err
		}

		*p.out = &ns
	}

	return t, nil
}

func mergeTicketUpdate(existing *api.Ticket, in *UpdateTicketInput) error {
	if in.Description != nil {
		existing.Description = *in.Description
	}

	if in.Notes != nil {
		existing.Notes = *in.Notes
	}

	if in.Priority != nil {
		existing.Priority = in.Priority
	}

	if in.ParentID.Present {
		if in.ParentID.Value == nil {
			existing.ParentId = nil
		} else {
			v := *in.ParentID.Value
			existing.ParentId = &v
		}
	}

	if in.RecurrenceCount != nil {
		existing.RecurrenceCount = in.RecurrenceCount
	}

	if in.RecurrenceUnit != nil {
		v := *in.RecurrenceUnit
		existing.RecurrenceUnit = &v
	}

	return applyTicketTimeUpdates(existing, in)
}

// applyTicketTimeUpdates applies the start_time timestamp field
// from in onto existing. An explicit empty string clears the timestamp.
func applyTicketTimeUpdates(existing *api.Ticket, in *UpdateTicketInput) error {
	for _, p := range []struct {
		s   *string
		out **int64
	}{
		{in.StartTime, &existing.StartTime},
	} {
		if p.s == nil {
			continue
		}

		if *p.s == "" {
			// Explicit empty string clears the timestamp.
			var z int64

			*p.out = &z

			continue
		}

		ns, err := parseRFC3339(*p.s)
		if err != nil {
			return err
		}

		*p.out = &ns
	}

	return nil
}

func setTicketTimestamp(ctx context.Context, getSession getSessionFunc, id, field string) (*mcp.CallToolResult, CreateTicketOutput, error) {
	sess, err := getSession(ctx)
	if err != nil {
		return nil, CreateTicketOutput{}, internalErr(err)
	}

	all, err := sess.GetTickets(ctx)
	if err != nil {
		return nil, CreateTicketOutput{}, GRPCStatusToMCPError(err)
	}

	var existing *api.Ticket

	for _, t := range all {
		if t.GetId() == id {
			existing = t

			break
		}
	}

	if existing == nil {
		return nil, CreateTicketOutput{}, &Error{Code: "not_found", Message: id}
	}

	now := nowNano()

	switch field {
	case "closed":
		existing.ClosedAt = &now
	case "completed":
		existing.CompletedAt = &now
	default:
		return nil, CreateTicketOutput{}, &Error{Code: "internal", Message: "unknown field " + field}
	}

	updated, err := sess.UpdateTicket(ctx, existing)
	if err != nil {
		return nil, CreateTicketOutput{}, GRPCStatusToMCPError(err)
	}

	return summaryResult(field + " " + updated.GetDescription()), CreateTicketOutput{Ticket: ticketToDTO(updated)}, nil
}

func nowNano() int64 { return time.Now().UnixNano() }
