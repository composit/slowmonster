package mcpserver

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"git.sr.ht/~mr_mattr/slowmonster/api"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/client"
)

// TicketDTO is the MCP-side shape of a ticket — same fields as api.Ticket
// but with timestamps as RFC3339 strings.
type TicketDTO struct {
	ID              string   `json:"id"`
	Description     string   `json:"description"`
	ClosedAt        string   `json:"closed_at,omitempty"`
	DaysInWeek      float64  `json:"days_in_week"`
	Priority        *int64   `json:"priority,omitempty"`
	ParentID        string   `json:"parent_id,omitempty"`
	StartTime       string   `json:"start_time,omitempty"`
	DueDate         string   `json:"due_date,omitempty"`
	Notes           string   `json:"notes"`
	CreatedAt       string   `json:"created_at"`
	UpdatedAt       string   `json:"updated_at"`
	Order           *float64 `json:"order,omitempty"`
	CompletedAt     string   `json:"completed_at,omitempty"`
	RecurrenceCount *int64   `json:"recurrence_count,omitempty"`
	RecurrenceUnit  string   `json:"recurrence_unit,omitempty"`
	StartTimeAnchor string   `json:"start_time_anchor,omitempty"`
	DueDateAnchor   string   `json:"due_date_anchor,omitempty"`
}

func ticketToDTO(t *api.Ticket) TicketDTO {
	d := TicketDTO{
		ID:              t.Id,
		Description:     t.Description,
		DaysInWeek:      t.DaysInWeek,
		ParentID:        derefStringPtr(t.ParentId),
		Notes:           t.Notes,
		CreatedAt:       formatUnixNano(t.CreatedAt),
		UpdatedAt:       formatUnixNano(t.UpdatedAt),
		ClosedAt:        formatUnixNano(derefInt64(t.ClosedAt)),
		StartTime:       formatUnixNano(derefInt64(t.StartTime)),
		DueDate:         formatUnixNano(derefInt64(t.DueDate)),
		CompletedAt:     formatUnixNano(derefInt64(t.CompletedAt)),
		RecurrenceUnit:  derefStringPtr(t.RecurrenceUnit),
		StartTimeAnchor: formatUnixNano(derefInt64(t.StartTimeAnchor)),
		DueDateAnchor:   formatUnixNano(derefInt64(t.DueDateAnchor)),
	}
	if t.Priority != nil {
		v := *t.Priority
		d.Priority = &v
	}
	if t.Order != nil {
		v := *t.Order
		d.Order = &v
	}
	if t.RecurrenceCount != nil {
		v := *t.RecurrenceCount
		d.RecurrenceCount = &v
	}
	return d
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

type ListTicketsInput struct {
	IncludeCompleted bool `json:"include_completed,omitempty" jsonschema:"include completed tickets"`
	IncludeClosed    bool `json:"include_closed,omitempty"    jsonschema:"include closed tickets"`
}
type ListTicketsOutput struct {
	Tickets []TicketDTO `json:"tickets"`
}

// ---- find_tickets ----

type FindTicketsInput struct {
	Query string `json:"query" jsonschema:"case-insensitive substring to search in description and notes"`
	Limit int    `json:"limit,omitempty" jsonschema:"max results (default 10)"`
}
type FindTicketsOutput struct {
	Tickets []TicketDTO `json:"tickets"`
}

// ---- get_ticket ----

type GetTicketInput struct {
	ID string `json:"id" jsonschema:"ticket UUID"`
}
type GetTicketOutput struct {
	Ticket TicketDTO `json:"ticket"`
}

// ---- create_ticket ----

type CreateTicketInput struct {
	Description     string  `json:"description"`
	ParentID        string  `json:"parent_id,omitempty"`
	Priority        *int64  `json:"priority,omitempty"`
	DaysInWeek      float64 `json:"days_in_week,omitempty"`
	StartTime       string  `json:"start_time,omitempty"`
	DueDate         string  `json:"due_date,omitempty"`
	Notes           string  `json:"notes,omitempty"`
	RecurrenceCount *int64  `json:"recurrence_count,omitempty"`
	RecurrenceUnit  string  `json:"recurrence_unit,omitempty"`
	StartTimeAnchor string  `json:"start_time_anchor,omitempty"`
	DueDateAnchor   string  `json:"due_date_anchor,omitempty"`
}
type CreateTicketOutput struct {
	Ticket TicketDTO `json:"ticket"`
}

// ---- update_ticket ----

type UpdateTicketInput struct {
	ID              string   `json:"id"`
	Description     *string  `json:"description,omitempty"`
	ParentID        *string  `json:"parent_id,omitempty"`
	Priority        *int64   `json:"priority,omitempty"`
	DaysInWeek      *float64 `json:"days_in_week,omitempty"`
	StartTime       *string  `json:"start_time,omitempty"`
	DueDate         *string  `json:"due_date,omitempty"`
	Notes           *string  `json:"notes,omitempty"`
	RecurrenceCount *int64   `json:"recurrence_count,omitempty"`
	RecurrenceUnit  *string  `json:"recurrence_unit,omitempty"`
}
type UpdateTicketOutput struct {
	Ticket TicketDTO `json:"ticket"`
}

// ---- close_ticket, complete_ticket ----

type SimpleTicketIDInput struct {
	ID string `json:"id"`
}

// ---- reorder_tickets ----

type ReorderTicketsInput struct {
	Orders []struct {
		TicketID string `json:"ticket_id"`
		Priority int64  `json:"priority"`
		Order    int64  `json:"order"`
	} `json:"orders"`
	ClearIDs []string `json:"clear_ids,omitempty"`
}
type ReorderTicketsOutput struct {
	OK bool `json:"ok"`
}

// ---- delete_ticket ----

type DeleteTicketInput struct {
	ID string `json:"id"`
}
type DeleteTicketOutput struct {
	OK bool `json:"ok"`
}

// registerTicketTools registers all nine ticket tools.
func registerTicketTools(s *mcp.Server, getSession func(ctx context.Context) (*client.Session, error)) {
	// list_tickets
	mcp.AddTool(s, &mcp.Tool{
		Name:        "list_tickets",
		Description: "List all tickets for the authenticated user. By default returns only open + uncompleted tickets.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true},
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in ListTicketsInput) (*mcp.CallToolResult, ListTicketsOutput, error) {
		if err := requireScope(ctx, "slowmo.read"); err != nil {
			return nil, ListTicketsOutput{}, err
		}
		sess, err := getSession(ctx)
		if err != nil {
			return nil, ListTicketsOutput{}, internalErr(err)
		}
		tickets, err := sess.GetTicketsCtx(ctx)
		if err != nil {
			return nil, ListTicketsOutput{}, GRPCStatusToMCPError(err)
		}
		out := ListTicketsOutput{Tickets: filterTickets(tickets, in.IncludeCompleted, in.IncludeClosed)}
		return summaryResult(fmt.Sprintf("%d tickets", len(out.Tickets))), out, nil
	})

	// find_tickets
	mcp.AddTool(s, &mcp.Tool{
		Name:        "find_tickets",
		Description: "Case-insensitive substring match against ticket description + notes. Returns up to `limit` matches (default 10).",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true},
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in FindTicketsInput) (*mcp.CallToolResult, FindTicketsOutput, error) {
		if err := requireScope(ctx, "slowmo.read"); err != nil {
			return nil, FindTicketsOutput{}, err
		}
		if in.Limit <= 0 {
			in.Limit = 10
		}
		sess, err := getSession(ctx)
		if err != nil {
			return nil, FindTicketsOutput{}, internalErr(err)
		}
		all, err := sess.GetTicketsCtx(ctx)
		if err != nil {
			return nil, FindTicketsOutput{}, GRPCStatusToMCPError(err)
		}
		q := strings.ToLower(in.Query)
		out := FindTicketsOutput{}
		for _, t := range all {
			if strings.Contains(strings.ToLower(t.Description), q) || strings.Contains(strings.ToLower(t.Notes), q) {
				out.Tickets = append(out.Tickets, ticketToDTO(t))
				if len(out.Tickets) >= in.Limit {
					break
				}
			}
		}
		return summaryResult(fmt.Sprintf("%d matches", len(out.Tickets))), out, nil
	})

	// get_ticket
	mcp.AddTool(s, &mcp.Tool{
		Name:        "get_ticket",
		Description: "Return a single ticket by UUID.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true},
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in GetTicketInput) (*mcp.CallToolResult, GetTicketOutput, error) {
		if err := requireScope(ctx, "slowmo.read"); err != nil {
			return nil, GetTicketOutput{}, err
		}
		sess, err := getSession(ctx)
		if err != nil {
			return nil, GetTicketOutput{}, internalErr(err)
		}
		all, err := sess.GetTicketsCtx(ctx)
		if err != nil {
			return nil, GetTicketOutput{}, GRPCStatusToMCPError(err)
		}
		for _, t := range all {
			if t.Id == in.ID {
				return summaryResult(t.Description), GetTicketOutput{Ticket: ticketToDTO(t)}, nil
			}
		}
		return nil, GetTicketOutput{}, &Error{Code: "not_found", Message: "no ticket with id " + in.ID}
	})

	// create_ticket
	mcp.AddTool(s, &mcp.Tool{
		Name:        "create_ticket",
		Description: "Create a new ticket. Returns the created Ticket including server-assigned id, created_at, updated_at.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in CreateTicketInput) (*mcp.CallToolResult, CreateTicketOutput, error) {
		if err := requireScope(ctx, "slowmo.write"); err != nil {
			return nil, CreateTicketOutput{}, err
		}
		sess, err := getSession(ctx)
		if err != nil {
			return nil, CreateTicketOutput{}, internalErr(err)
		}
		t, err := buildTicketForCreate(in)
		if err != nil {
			return nil, CreateTicketOutput{}, &Error{Code: "invalid_input", Message: err.Error()}
		}
		if err := sess.CreateTicket(t); err != nil {
			return nil, CreateTicketOutput{}, GRPCStatusToMCPError(err)
		}
		// Re-fetch to return the persisted row (CreateTicket returns nothing on the wrapper).
		all, err := sess.GetTicketsCtx(ctx)
		if err != nil {
			return nil, CreateTicketOutput{}, GRPCStatusToMCPError(err)
		}
		for _, x := range all {
			if x.Description == t.Description && x.ParentId == t.ParentId {
				return summaryResult("created " + x.Description), CreateTicketOutput{Ticket: ticketToDTO(x)}, nil
			}
		}
		return summaryResult("created"), CreateTicketOutput{Ticket: ticketToDTO(t)}, nil
	})

	// update_ticket
	mcp.AddTool(s, &mcp.Tool{
		Name:        "update_ticket",
		Description: "Partial update of a ticket. Fields not provided are left unchanged on the server.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in UpdateTicketInput) (*mcp.CallToolResult, UpdateTicketOutput, error) {
		if err := requireScope(ctx, "slowmo.write"); err != nil {
			return nil, UpdateTicketOutput{}, err
		}
		sess, err := getSession(ctx)
		if err != nil {
			return nil, UpdateTicketOutput{}, internalErr(err)
		}
		all, err := sess.GetTicketsCtx(ctx)
		if err != nil {
			return nil, UpdateTicketOutput{}, GRPCStatusToMCPError(err)
		}
		var existing *api.Ticket
		for _, t := range all {
			if t.Id == in.ID {
				existing = t
				break
			}
		}
		if existing == nil {
			return nil, UpdateTicketOutput{}, &Error{Code: "not_found", Message: in.ID}
		}
		if err := mergeTicketUpdate(existing, in); err != nil {
			return nil, UpdateTicketOutput{}, &Error{Code: "invalid_input", Message: err.Error()}
		}
		if err := sess.UpdateTicket(existing); err != nil {
			return nil, UpdateTicketOutput{}, GRPCStatusToMCPError(err)
		}
		return summaryResult("updated " + existing.Description), UpdateTicketOutput{Ticket: ticketToDTO(existing)}, nil
	})

	// close_ticket
	mcp.AddTool(s, &mcp.Tool{
		Name:        "close_ticket",
		Description: "Close a ticket by setting closed_at = now. Distinct from delete.",
		Annotations: &mcp.ToolAnnotations{IdempotentHint: true},
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in SimpleTicketIDInput) (*mcp.CallToolResult, CreateTicketOutput, error) {
		if err := requireScope(ctx, "slowmo.write"); err != nil {
			return nil, CreateTicketOutput{}, err
		}
		return setTicketTimestamp(ctx, getSession, in.ID, "closed")
	})

	// complete_ticket
	mcp.AddTool(s, &mcp.Tool{
		Name:        "complete_ticket",
		Description: "Mark a ticket completed by setting completed_at = now.",
		Annotations: &mcp.ToolAnnotations{IdempotentHint: true},
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in SimpleTicketIDInput) (*mcp.CallToolResult, CreateTicketOutput, error) {
		if err := requireScope(ctx, "slowmo.write"); err != nil {
			return nil, CreateTicketOutput{}, err
		}
		return setTicketTimestamp(ctx, getSession, in.ID, "completed")
	})

	// reorder_tickets
	mcp.AddTool(s, &mcp.Tool{
		Name:        "reorder_tickets",
		Description: "Set priority and ordering for a batch of tickets, optionally clearing priorities on others.",
		Annotations: &mcp.ToolAnnotations{IdempotentHint: true},
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in ReorderTicketsInput) (*mcp.CallToolResult, ReorderTicketsOutput, error) {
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
		if err := sess.ReorderTickets(orders, in.ClearIDs); err != nil {
			return nil, ReorderTicketsOutput{}, GRPCStatusToMCPError(err)
		}
		return summaryResult(fmt.Sprintf("reordered %d", len(orders))), ReorderTicketsOutput{OK: true}, nil
	})

	// delete_ticket
	mcp.AddTool(s, &mcp.Tool{
		Name:        "delete_ticket",
		Description: "Delete a ticket. NOTE: server-side handler is currently unimplemented; this tool will return 'unimplemented' until the upstream RPC lands.",
		Annotations: &mcp.ToolAnnotations{DestructiveHint: boolPtr(true)},
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in DeleteTicketInput) (*mcp.CallToolResult, DeleteTicketOutput, error) {
		if err := requireScope(ctx, "slowmo.write"); err != nil {
			return nil, DeleteTicketOutput{}, err
		}
		sess, err := getSession(ctx)
		if err != nil {
			return nil, DeleteTicketOutput{}, internalErr(err)
		}
		if err := sess.DeleteTicket(&api.Ticket{Id: in.ID}); err != nil {
			return nil, DeleteTicketOutput{}, GRPCStatusToMCPError(err)
		}
		// DeleteTicket currently returns nil even though server-side is unimplemented;
		// surface this honestly to the AI client.
		return nil, DeleteTicketOutput{}, &Error{Code: "unimplemented", Message: "TicketServ.DeleteTicket is not implemented in the slowmonster server"}
	})
}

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

func filterTickets(in []*api.Ticket, includeCompleted, includeClosed bool) []TicketDTO {
	out := make([]TicketDTO, 0, len(in))
	for _, t := range in {
		if !includeClosed && t.ClosedAt != nil && *t.ClosedAt != 0 {
			continue
		}
		if !includeCompleted && t.CompletedAt != nil && *t.CompletedAt != 0 {
			continue
		}
		out = append(out, ticketToDTO(t))
	}
	return out
}

func buildTicketForCreate(in CreateTicketInput) (*api.Ticket, error) {
	t := &api.Ticket{
		Description:     in.Description,
		Notes:           in.Notes,
		DaysInWeek:      in.DaysInWeek,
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
		s   string
		out **int64
	}{
		{in.StartTime, &t.StartTime},
		{in.DueDate, &t.DueDate},
		{in.StartTimeAnchor, &t.StartTimeAnchor},
		{in.DueDateAnchor, &t.DueDateAnchor},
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

func mergeTicketUpdate(existing *api.Ticket, in UpdateTicketInput) error {
	if in.Description != nil {
		existing.Description = *in.Description
	}
	if in.Notes != nil {
		existing.Notes = *in.Notes
	}
	if in.DaysInWeek != nil {
		existing.DaysInWeek = *in.DaysInWeek
	}
	if in.Priority != nil {
		existing.Priority = in.Priority
	}
	if in.ParentID != nil {
		v := *in.ParentID
		existing.ParentId = &v
	}
	if in.RecurrenceCount != nil {
		existing.RecurrenceCount = in.RecurrenceCount
	}
	if in.RecurrenceUnit != nil {
		v := *in.RecurrenceUnit
		existing.RecurrenceUnit = &v
	}
	for _, p := range []struct {
		s   *string
		out **int64
	}{
		{in.StartTime, &existing.StartTime},
		{in.DueDate, &existing.DueDate},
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

func setTicketTimestamp(ctx context.Context, getSession func(ctx context.Context) (*client.Session, error), id, field string) (*mcp.CallToolResult, CreateTicketOutput, error) {
	sess, err := getSession(ctx)
	if err != nil {
		return nil, CreateTicketOutput{}, internalErr(err)
	}
	all, err := sess.GetTicketsCtx(ctx)
	if err != nil {
		return nil, CreateTicketOutput{}, GRPCStatusToMCPError(err)
	}
	var existing *api.Ticket
	for _, t := range all {
		if t.Id == id {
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
	if err := sess.UpdateTicket(existing); err != nil {
		return nil, CreateTicketOutput{}, GRPCStatusToMCPError(err)
	}
	return summaryResult(field + " " + existing.Description), CreateTicketOutput{Ticket: ticketToDTO(existing)}, nil
}

func nowNano() int64 { return timeNowNano() }

// timeNowNano is a var so tests can stub it.
var timeNowNano = func() int64 { return timeNow().UnixNano() }
var timeNow = time.Now

func boolPtr(b bool) *bool { return &b }
