package mcpserver

import (
	"context"
	"fmt"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"git.sr.ht/~mr_mattr/slowmonster/api"
)

// TimeDTO is the MCP-side shape of a time entry with RFC3339 timestamps.
type TimeDTO struct {
	ID          string `json:"id"`
	TicketID    string `json:"ticket_id"`
	Description string `json:"description"`
	StartedAt   string `json:"started_at"`
	EndedAt     string `json:"ended_at,omitempty"`
	CreatedAt   string `json:"created_at"`
	UpdatedAt   string `json:"updated_at"`
}

func timeToDTO(t *api.Time) TimeDTO {
	return TimeDTO{
		ID: t.GetId(), TicketID: t.GetTicketId(), Description: t.GetDescription(),
		StartedAt: formatUnixNano(t.GetStartedAt()),
		EndedAt:   formatUnixNano(t.GetEndedAt()),
		CreatedAt: formatUnixNano(t.GetCreatedAt()),
		UpdatedAt: formatUnixNano(t.GetUpdatedAt()),
	}
}

// ListTimesInput is the input for list_times.
type ListTimesInput struct {
	StartedAfter  string   `json:"started_after,omitempty"`
	StartedBefore string   `json:"started_before,omitempty"`
	TicketIDs     []string `json:"ticket_ids,omitempty"`
	OmitEnded     bool     `json:"omit_ended,omitempty"`
}

// ListTimesOutput is the output for list_times.
type ListTimesOutput struct {
	Times []TimeDTO `json:"times"`
}

// GetTimeInput is the input for get_time.
type GetTimeInput struct {
	ID string `json:"id"`
}

// GetTimeOutput is the output for get_time.
type GetTimeOutput struct {
	Time TimeDTO `json:"time"`
}

// CreateTimeInput is the input for create_time.
type CreateTimeInput struct {
	TicketID    string `json:"ticket_id"`
	StartedAt   string `json:"started_at"`
	EndedAt     string `json:"ended_at,omitempty"`
	Description string `json:"description,omitempty"`
}

// CreateTimeOutput is the output for create_time.
type CreateTimeOutput struct {
	Time TimeDTO `json:"time"`
}

// UpdateTimeInput is the input for update_time.
type UpdateTimeInput struct {
	TicketID    *string `json:"ticket_id,omitempty"`
	StartedAt   *string `json:"started_at,omitempty"`
	EndedAt     *string `json:"ended_at,omitempty"`
	Description *string `json:"description,omitempty"`
	ID          string  `json:"id"`
}

// UpdateTimeOutput is the output for update_time.
type UpdateTimeOutput struct {
	Time TimeDTO `json:"time"`
}

// DeleteTimeInput is the input for delete_time.
type DeleteTimeInput struct {
	ID string `json:"id"`
}

// DeleteTimeOutput is the output for delete_time.
type DeleteTimeOutput struct {
	OK bool `json:"ok"`
}

func registerTimeTools(s *mcp.Server, getSession getSessionFunc) {
	mcp.AddTool(s, &mcp.Tool{
		Name:        "list_times",
		Description: "List time entries. Filter by ticket_ids, started_after/before (RFC 3339), or omit_ended.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true},
	}, listTimesHandler(getSession))

	mcp.AddTool(s, &mcp.Tool{
		Name:        "get_time",
		Description: "Get a single time entry by id.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true},
	}, getTimeHandler(getSession))

	mcp.AddTool(s, &mcp.Tool{
		Name:        "create_time",
		Description: "Create a time entry. started_at and ended_at are RFC 3339 strings. Omit ended_at for an open interval.",
	}, createTimeHandler(getSession))

	mcp.AddTool(s, &mcp.Tool{
		Name:        "update_time",
		Description: "Partial update of a time entry.",
	}, updateTimeHandler(getSession))

	mcp.AddTool(s, &mcp.Tool{
		Name:        "delete_time",
		Description: "Delete a time entry.",
		Annotations: &mcp.ToolAnnotations{DestructiveHint: new(true)},
	}, deleteTimeHandler(getSession))
}

func listTimesHandler(getSession getSessionFunc) func(context.Context, *mcp.CallToolRequest, ListTimesInput) (*mcp.CallToolResult, ListTimesOutput, error) {
	return func(ctx context.Context, _ *mcp.CallToolRequest, in ListTimesInput) (*mcp.CallToolResult, ListTimesOutput, error) {
		if err := requireScope(ctx, "slowmo.read"); err != nil {
			return nil, ListTimesOutput{}, err
		}

		sess, err := getSession(ctx)
		if err != nil {
			return nil, ListTimesOutput{}, internalErr(err)
		}

		q := &api.TimeQuery{TicketIds: in.TicketIDs, OmitEnded: in.OmitEnded}
		if in.StartedAfter != "" {
			var ns int64

			ns, err = parseRFC3339(in.StartedAfter)
			if err != nil {
				return nil, ListTimesOutput{}, &Error{Code: "invalid_input", Message: err.Error()}
			}

			q.StartedAfter = ns
		}

		if in.StartedBefore != "" {
			var ns int64

			ns, err = parseRFC3339(in.StartedBefore)
			if err != nil {
				return nil, ListTimesOutput{}, &Error{Code: "invalid_input", Message: err.Error()}
			}

			q.StartedBefore = ns
		}

		times, err := sess.GetTimesCtx(ctx, q)
		if err != nil {
			return nil, ListTimesOutput{}, GRPCStatusToMCPError(err)
		}

		out := ListTimesOutput{Times: make([]TimeDTO, 0, len(times))}
		for _, t := range times {
			out.Times = append(out.Times, timeToDTO(t))
		}

		return summaryResult(fmt.Sprintf("%d times", len(out.Times))), out, nil
	}
}

//nolint:dupl // parallel per-resource get-by-id handler; entity/DTO types differ from get_amount
func getTimeHandler(getSession getSessionFunc) func(context.Context, *mcp.CallToolRequest, GetTimeInput) (*mcp.CallToolResult, GetTimeOutput, error) {
	return func(ctx context.Context, _ *mcp.CallToolRequest, in GetTimeInput) (*mcp.CallToolResult, GetTimeOutput, error) {
		if err := requireScope(ctx, "slowmo.read"); err != nil {
			return nil, GetTimeOutput{}, err
		}

		sess, err := getSession(ctx)
		if err != nil {
			return nil, GetTimeOutput{}, internalErr(err)
		}

		times, err := sess.GetTimesCtx(ctx, &api.TimeQuery{})
		if err != nil {
			return nil, GetTimeOutput{}, GRPCStatusToMCPError(err)
		}

		for _, t := range times {
			if t.GetId() == in.ID {
				return summaryResult(t.GetDescription()), GetTimeOutput{Time: timeToDTO(t)}, nil
			}
		}

		return nil, GetTimeOutput{}, &Error{Code: "not_found", Message: in.ID}
	}
}

func createTimeHandler(getSession getSessionFunc) func(context.Context, *mcp.CallToolRequest, CreateTimeInput) (*mcp.CallToolResult, CreateTimeOutput, error) {
	return func(ctx context.Context, _ *mcp.CallToolRequest, in CreateTimeInput) (*mcp.CallToolResult, CreateTimeOutput, error) {
		if err := requireScope(ctx, "slowmo.write"); err != nil {
			return nil, CreateTimeOutput{}, err
		}

		sess, err := getSession(ctx)
		if err != nil {
			return nil, CreateTimeOutput{}, internalErr(err)
		}

		started, err := parseRFC3339(in.StartedAt)
		if err != nil {
			return nil, CreateTimeOutput{}, &Error{Code: "invalid_input", Message: err.Error()}
		}

		t := &api.Time{TicketId: in.TicketID, StartedAt: started, Description: in.Description}
		if in.EndedAt != "" {
			var ns int64

			ns, err = parseRFC3339(in.EndedAt)
			if err != nil {
				return nil, CreateTimeOutput{}, &Error{Code: "invalid_input", Message: err.Error()}
			}

			t.EndedAt = ns
		}

		if err := sess.CreateTimeCtx(ctx, t); err != nil {
			return nil, CreateTimeOutput{}, GRPCStatusToMCPError(err)
		}

		return summaryResult("created time"), CreateTimeOutput{Time: timeToDTO(t)}, nil
	}
}

//nolint:dupl // parallel per-resource update handler; entity/DTO types differ from update_amount
func updateTimeHandler(getSession getSessionFunc) func(context.Context, *mcp.CallToolRequest, UpdateTimeInput) (*mcp.CallToolResult, UpdateTimeOutput, error) {
	return func(ctx context.Context, _ *mcp.CallToolRequest, in UpdateTimeInput) (*mcp.CallToolResult, UpdateTimeOutput, error) {
		if err := requireScope(ctx, "slowmo.write"); err != nil {
			return nil, UpdateTimeOutput{}, err
		}

		sess, err := getSession(ctx)
		if err != nil {
			return nil, UpdateTimeOutput{}, internalErr(err)
		}

		all, err := sess.GetTimesCtx(ctx, &api.TimeQuery{})
		if err != nil {
			return nil, UpdateTimeOutput{}, GRPCStatusToMCPError(err)
		}

		var existing *api.Time

		for _, t := range all {
			if t.GetId() == in.ID {
				existing = t

				break
			}
		}

		if existing == nil {
			return nil, UpdateTimeOutput{}, &Error{Code: "not_found", Message: in.ID}
		}

		if err := mergeTimeUpdate(existing, in); err != nil {
			return nil, UpdateTimeOutput{}, &Error{Code: "invalid_input", Message: err.Error()}
		}

		if err := sess.UpdateTimeCtx(ctx, existing); err != nil {
			return nil, UpdateTimeOutput{}, GRPCStatusToMCPError(err)
		}

		return summaryResult("updated time"), UpdateTimeOutput{Time: timeToDTO(existing)}, nil
	}
}

// mergeTimeUpdate applies the non-nil fields of in onto existing.
func mergeTimeUpdate(existing *api.Time, in UpdateTimeInput) error {
	if in.TicketID != nil {
		existing.TicketId = *in.TicketID
	}

	if in.Description != nil {
		existing.Description = *in.Description
	}

	return applyTimeUpdates(existing, in)
}

// applyTimeUpdates applies the started_at / ended_at timestamp fields from in
// onto existing. An explicit empty string clears the timestamp.
func applyTimeUpdates(existing *api.Time, in UpdateTimeInput) error {
	for _, p := range []struct {
		in  *string
		out *int64
	}{
		{in.StartedAt, &existing.StartedAt},
		{in.EndedAt, &existing.EndedAt},
	} {
		if p.in == nil {
			continue
		}

		if *p.in == "" {
			*p.out = 0

			continue
		}

		ns, err := parseRFC3339(*p.in)
		if err != nil {
			return err
		}

		*p.out = ns
	}

	return nil
}

func deleteTimeHandler(getSession getSessionFunc) func(context.Context, *mcp.CallToolRequest, DeleteTimeInput) (*mcp.CallToolResult, DeleteTimeOutput, error) {
	return func(ctx context.Context, _ *mcp.CallToolRequest, in DeleteTimeInput) (*mcp.CallToolResult, DeleteTimeOutput, error) {
		if err := requireScope(ctx, "slowmo.write"); err != nil {
			return nil, DeleteTimeOutput{}, err
		}

		sess, err := getSession(ctx)
		if err != nil {
			return nil, DeleteTimeOutput{}, internalErr(err)
		}

		if err := sess.DeleteTimeCtx(ctx, &api.Time{Id: in.ID}); err != nil {
			return nil, DeleteTimeOutput{}, GRPCStatusToMCPError(err)
		}

		return summaryResult("deleted"), DeleteTimeOutput{OK: true}, nil
	}
}
