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
	Priority        *int64   `json:"priority,omitempty"`
	RecurrenceCount *int64   `json:"recurrence_count,omitempty"`
	Order           *float64 `json:"order,omitempty"`
	Notes           string   `json:"notes"`
	UpdatedAt       string   `json:"updated_at"`
	ParentID        string   `json:"parent_id,omitempty"`
	StartTime       string   `json:"start_time,omitempty"`
	DueDate         string   `json:"due_date,omitempty"`
	ID              string   `json:"id"`
	CreatedAt       string   `json:"created_at"`
	DueDateAnchor   string   `json:"due_date_anchor,omitempty"`
	ClosedAt        string   `json:"closed_at,omitempty"`
	CompletedAt     string   `json:"completed_at,omitempty"`
	Description     string   `json:"description"`
	RecurrenceUnit  string   `json:"recurrence_unit,omitempty"`
	StartTimeAnchor string   `json:"start_time_anchor,omitempty"`
	DaysInWeek      float64  `json:"days_in_week"`
}

func ticketToDTO(t *api.Ticket) TicketDTO {
	d := TicketDTO{
		ID:              t.GetId(),
		Description:     t.GetDescription(),
		DaysInWeek:      t.GetDaysInWeek(),
		ParentID:        derefStringPtr(t.ParentId),
		Notes:           t.GetNotes(),
		CreatedAt:       formatUnixNano(t.GetCreatedAt()),
		UpdatedAt:       formatUnixNano(t.GetUpdatedAt()),
		ClosedAt:        formatUnixNano(derefInt64(t.ClosedAt)),
		StartTime:       formatUnixNano(derefInt64(t.StartTime)),
		DueDate:         formatUnixNano(derefInt64(t.DueDate)),
		CompletedAt:     formatUnixNano(derefInt64(t.CompletedAt)),
		RecurrenceUnit:  derefStringPtr(t.RecurrenceUnit),
		StartTimeAnchor: formatUnixNano(derefInt64(t.StartTimeAnchor)),
		DueDateAnchor:   formatUnixNano(derefInt64(t.DueDateAnchor)),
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
	DueDate     string   `json:"due_date,omitempty"`
	ClosedAt    string   `json:"closed_at,omitempty"`
	CompletedAt string   `json:"completed_at,omitempty"`
	CreatedAt   string   `json:"created_at"`
	UpdatedAt   string   `json:"updated_at"`
	DaysInWeek  float64  `json:"days_in_week"`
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
		DaysInWeek:  d.DaysInWeek,
		StartTime:   d.StartTime,
		DueDate:     d.DueDate,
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

	for _, it := range items {
		prio := "P-"
		if it.Priority != nil {
			prio = fmt.Sprintf("P%d", *it.Priority)
		}

		fmt.Fprintf(&b, "%s\t%s\t%s\n", prio, it.ID, it.Description)
	}

	return strings.TrimRight(b.String(), "\n")
}

// formatTicketDetail renders a single ticket (including its full notes) for
// get_ticket's Content block — the one read path where notes are surfaced.
func formatTicketDetail(d TicketDTO) string {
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

	if d.DueDate != "" {
		fmt.Fprintf(&b, "due_date: %s\n", d.DueDate)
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
	Priority         *int64 `json:"priority,omitempty"          jsonschema:"if set, return only tickets whose priority exactly equals this value"`
	IncludeCompleted bool   `json:"include_completed,omitempty" jsonschema:"include completed tickets"`
	IncludeClosed    bool   `json:"include_closed,omitempty"    jsonschema:"include closed tickets"`
}
type ListTicketsOutput struct {
	Tickets []TicketListItem `json:"tickets"`
}

// ---- find_tickets ----

type FindTicketsInput struct {
	Query string `json:"query" jsonschema:"case-insensitive substring to search in description and notes"`
	Limit int    `json:"limit,omitempty" jsonschema:"max results (default 10)"`
}
type FindTicketsOutput struct {
	Tickets []TicketListItem `json:"tickets"`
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
	Priority        *int64  `json:"priority,omitempty"`
	RecurrenceCount *int64  `json:"recurrence_count,omitempty"`
	Description     string  `json:"description"`
	ParentID        string  `json:"parent_id,omitempty"`
	StartTime       string  `json:"start_time,omitempty"`
	DueDate         string  `json:"due_date,omitempty"`
	Notes           string  `json:"notes,omitempty"`
	RecurrenceUnit  string  `json:"recurrence_unit,omitempty"`
	StartTimeAnchor string  `json:"start_time_anchor,omitempty"`
	DueDateAnchor   string  `json:"due_date_anchor,omitempty"`
	DaysInWeek      float64 `json:"days_in_week,omitempty"`
}
type CreateTicketOutput struct {
	Ticket TicketDTO `json:"ticket"`
}

// ---- update_ticket ----

type UpdateTicketInput struct {
	Description     *string  `json:"description,omitempty"`
	ParentID        *string  `json:"parent_id,omitempty"`
	Priority        *int64   `json:"priority,omitempty"`
	DaysInWeek      *float64 `json:"days_in_week,omitempty"`
	StartTime       *string  `json:"start_time,omitempty"`
	DueDate         *string  `json:"due_date,omitempty"`
	Notes           *string  `json:"notes,omitempty"`
	RecurrenceCount *int64   `json:"recurrence_count,omitempty"`
	RecurrenceUnit  *string  `json:"recurrence_unit,omitempty"`
	ID              string   `json:"id"`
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
		Description: "List tickets for the authenticated user. By default returns only open + uncompleted tickets. Pass `priority` to return only tickets at that exact priority (e.g. 1). Notes are omitted from list results to keep them small — fetch a ticket's notes with get_ticket.",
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

		out := ListTicketsOutput{Tickets: filterTickets(tickets, in.IncludeCompleted, in.IncludeClosed, in.Priority)}

		return summaryResult(formatTicketList(out.Tickets)), out, nil
	})

	// find_tickets
	mcp.AddTool(s, &mcp.Tool{
		Name:        "find_tickets",
		Description: "Case-insensitive substring match against ticket description + notes. Returns up to `limit` matches (default 10). Notes are omitted from results to keep them small — fetch a match's notes with get_ticket.",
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
			if strings.Contains(strings.ToLower(t.GetDescription()), q) || strings.Contains(strings.ToLower(t.GetNotes()), q) {
				out.Tickets = append(out.Tickets, ticketToListItem(t))
				if len(out.Tickets) >= in.Limit {
					break
				}
			}
		}

		return summaryResult(formatTicketList(out.Tickets)), out, nil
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
			if t.GetId() == in.ID {
				d := ticketToDTO(t)

				return summaryResult(formatTicketDetail(d)), GetTicketOutput{Ticket: d}, nil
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

		created, err := sess.CreateTicketCtx(ctx, t)
		if err != nil {
			return nil, CreateTicketOutput{}, GRPCStatusToMCPError(err)
		}

		return summaryResult("created " + created.GetDescription()), CreateTicketOutput{Ticket: ticketToDTO(created)}, nil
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
			if t.GetId() == in.ID {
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

		updated, err := sess.UpdateTicketCtx(ctx, existing)
		if err != nil {
			return nil, UpdateTicketOutput{}, GRPCStatusToMCPError(err)
		}

		return summaryResult("updated " + updated.GetDescription()), UpdateTicketOutput{Ticket: ticketToDTO(updated)}, nil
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

		if err := sess.ReorderTicketsCtx(ctx, orders, in.ClearIDs); err != nil {
			return nil, ReorderTicketsOutput{}, GRPCStatusToMCPError(err)
		}

		return summaryResult(fmt.Sprintf("reordered %d", len(orders))), ReorderTicketsOutput{OK: true}, nil
	})

	// delete_ticket
	mcp.AddTool(s, &mcp.Tool{
		Name:        "delete_ticket",
		Description: "Delete a ticket. NOTE: server-side handler is currently unimplemented; this tool will return 'unimplemented' until the upstream RPC lands.",
		Annotations: &mcp.ToolAnnotations{DestructiveHint: new(true)},
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in DeleteTicketInput) (*mcp.CallToolResult, DeleteTicketOutput, error) {
		if err := requireScope(ctx, "slowmo.write"); err != nil {
			return nil, DeleteTicketOutput{}, err
		}
		// Upstream DeleteTicket RPC is not defined; surface it honestly.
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

func filterTickets(in []*api.Ticket, includeCompleted, includeClosed bool, priority *int64) []TicketListItem {
	out := make([]TicketListItem, 0, len(in))
	for _, t := range in {
		if !includeClosed && t.ClosedAt != nil && t.GetClosedAt() != 0 {
			continue
		}

		if !includeCompleted && t.CompletedAt != nil && t.GetCompletedAt() != 0 {
			continue
		}

		if priority != nil && (t.Priority == nil || t.GetPriority() != *priority) {
			continue
		}

		out = append(out, ticketToListItem(t))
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
		out **int64
		s   string
	}{
		{s: in.StartTime, out: &t.StartTime},
		{s: in.DueDate, out: &t.DueDate},
		{s: in.StartTimeAnchor, out: &t.StartTimeAnchor},
		{s: in.DueDateAnchor, out: &t.DueDateAnchor},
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

	updated, err := sess.UpdateTicketCtx(ctx, existing)
	if err != nil {
		return nil, CreateTicketOutput{}, GRPCStatusToMCPError(err)
	}

	return summaryResult(field + " " + updated.GetDescription()), CreateTicketOutput{Ticket: ticketToDTO(updated)}, nil
}

func nowNano() int64 { return timeNowNano() }

// timeNowNano is a var so tests can stub it.
var (
	timeNowNano = func() int64 { return timeNow().UnixNano() }
	timeNow     = time.Now
)

//go:fix inline
func boolPtr(b bool) *bool { return new(b) }
