package mcpserver

import (
	"context"
	"fmt"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"git.sr.ht/~mr_mattr/slowmonster/api"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/client"
)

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

type ListTimesInput struct {
	StartedAfter  string   `json:"started_after,omitempty"`
	StartedBefore string   `json:"started_before,omitempty"`
	TicketIDs     []string `json:"ticket_ids,omitempty"`
	OmitEnded     bool     `json:"omit_ended,omitempty"`
}
type ListTimesOutput struct {
	Times []TimeDTO `json:"times"`
}

type GetTimeInput struct {
	ID string `json:"id"`
}
type GetTimeOutput struct {
	Time TimeDTO `json:"time"`
}

type CreateTimeInput struct {
	TicketID    string `json:"ticket_id"`
	StartedAt   string `json:"started_at"`
	EndedAt     string `json:"ended_at,omitempty"`
	Description string `json:"description,omitempty"`
}
type CreateTimeOutput struct {
	Time TimeDTO `json:"time"`
}

type UpdateTimeInput struct {
	TicketID    *string `json:"ticket_id,omitempty"`
	StartedAt   *string `json:"started_at,omitempty"`
	EndedAt     *string `json:"ended_at,omitempty"`
	Description *string `json:"description,omitempty"`
	ID          string  `json:"id"`
}
type UpdateTimeOutput struct {
	Time TimeDTO `json:"time"`
}

type DeleteTimeInput struct {
	ID string `json:"id"`
}
type DeleteTimeOutput struct {
	OK bool `json:"ok"`
}

func registerTimeTools(s *mcp.Server, getSession func(ctx context.Context) (*client.Session, error)) {
	mcp.AddTool(s, &mcp.Tool{
		Name:        "list_times",
		Description: "List time entries. Filter by ticket_ids, started_after/before (RFC 3339), or omit_ended.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true},
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in ListTimesInput) (*mcp.CallToolResult, ListTimesOutput, error) {
		if err := requireScope(ctx, "slowmo.read"); err != nil {
			return nil, ListTimesOutput{}, err
		}

		sess, err := getSession(ctx)
		if err != nil {
			return nil, ListTimesOutput{}, internalErr(err)
		}

		q := &api.TimeQuery{TicketIds: in.TicketIDs, OmitEnded: in.OmitEnded}
		if in.StartedAfter != "" {
			ns, err := parseRFC3339(in.StartedAfter)
			if err != nil {
				return nil, ListTimesOutput{}, &Error{Code: "invalid_input", Message: err.Error()}
			}

			q.StartedAfter = ns
		}

		if in.StartedBefore != "" {
			ns, err := parseRFC3339(in.StartedBefore)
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
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "get_time",
		Description: "Get a single time entry by id.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true},
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in GetTimeInput) (*mcp.CallToolResult, GetTimeOutput, error) {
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
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "create_time",
		Description: "Create a time entry. started_at and ended_at are RFC 3339 strings. Omit ended_at for an open interval.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in CreateTimeInput) (*mcp.CallToolResult, CreateTimeOutput, error) {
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
			ns, err := parseRFC3339(in.EndedAt)
			if err != nil {
				return nil, CreateTimeOutput{}, &Error{Code: "invalid_input", Message: err.Error()}
			}

			t.EndedAt = ns
		}

		if err := sess.CreateTimeCtx(ctx, t); err != nil {
			return nil, CreateTimeOutput{}, GRPCStatusToMCPError(err)
		}

		return summaryResult("created time"), CreateTimeOutput{Time: timeToDTO(t)}, nil
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "update_time",
		Description: "Partial update of a time entry.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in UpdateTimeInput) (*mcp.CallToolResult, UpdateTimeOutput, error) {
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

		if in.TicketID != nil {
			existing.TicketId = *in.TicketID
		}

		if in.Description != nil {
			existing.Description = *in.Description
		}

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
				return nil, UpdateTimeOutput{}, &Error{Code: "invalid_input", Message: err.Error()}
			}

			*p.out = ns
		}

		if err := sess.UpdateTimeCtx(ctx, existing); err != nil {
			return nil, UpdateTimeOutput{}, GRPCStatusToMCPError(err)
		}

		return summaryResult("updated time"), UpdateTimeOutput{Time: timeToDTO(existing)}, nil
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "delete_time",
		Description: "Delete a time entry.",
		Annotations: &mcp.ToolAnnotations{DestructiveHint: new(true)},
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in DeleteTimeInput) (*mcp.CallToolResult, DeleteTimeOutput, error) {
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
	})
}
