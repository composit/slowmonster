package mcpserver

import (
	"context"
	"fmt"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"git.sr.ht/~mr_mattr/slowmonster/api"
)

// AmountDTO is the MCP-side shape of an amount — same fields as api.Amount
// but with timestamps as RFC3339 strings.
type AmountDTO struct {
	ID          string  `json:"id"`
	TicketID    string  `json:"ticket_id"`
	Description string  `json:"description"`
	AmountedAt  string  `json:"amounted_at"`
	CreatedAt   string  `json:"created_at"`
	UpdatedAt   string  `json:"updated_at"`
	Amount      float64 `json:"amount"`
}

func amountToDTO(a *api.Amount) AmountDTO {
	return AmountDTO{
		ID: a.GetId(), TicketID: a.GetTicketId(), Description: a.GetDescription(), Amount: a.GetAmount(),
		AmountedAt: formatUnixNano(a.GetAmountedAt()),
		CreatedAt:  formatUnixNano(a.GetCreatedAt()),
		UpdatedAt:  formatUnixNano(a.GetUpdatedAt()),
	}
}

// ListAmountsInput is the input for list_amounts.
type ListAmountsInput struct {
	AmountedAfter  string   `json:"amounted_after,omitempty"`
	AmountedBefore string   `json:"amounted_before,omitempty"`
	TicketIDs      []string `json:"ticket_ids,omitempty"`
}

// ListAmountsOutput is the output for list_amounts.
type ListAmountsOutput struct {
	Amounts []AmountDTO `json:"amounts"`
}

// GetAmountInput is the input for get_amount.
type GetAmountInput struct {
	ID string `json:"id"`
}

// GetAmountOutput is the output for get_amount.
type GetAmountOutput struct {
	Amount AmountDTO `json:"amount"`
}

// CreateAmountInput is the input for create_amount.
type CreateAmountInput struct {
	TicketID    string  `json:"ticket_id"`
	AmountedAt  string  `json:"amounted_at,omitempty"`
	Description string  `json:"description,omitempty"`
	Amount      float64 `json:"amount"`
}

// CreateAmountOutput is the output for create_amount.
type CreateAmountOutput struct {
	Amount AmountDTO `json:"amount"`
}

// UpdateAmountInput is the input for update_amount.
type UpdateAmountInput struct {
	TicketID    *string  `json:"ticket_id,omitempty"`
	Amount      *float64 `json:"amount,omitempty"`
	AmountedAt  *string  `json:"amounted_at,omitempty"`
	Description *string  `json:"description,omitempty"`
	ID          string   `json:"id"`
}

// UpdateAmountOutput is the output for update_amount.
type UpdateAmountOutput struct {
	Amount AmountDTO `json:"amount"`
}

// DeleteAmountInput is the input for delete_amount.
type DeleteAmountInput struct {
	ID string `json:"id"`
}

// DeleteAmountOutput is the output for delete_amount.
type DeleteAmountOutput struct {
	OK bool `json:"ok"`
}

func registerAmountTools(s *mcp.Server, getSession getSessionFunc) {
	mcp.AddTool(s, &mcp.Tool{
		Name:        "list_amounts",
		Description: "List amount entries. Filter by ticket_ids, amounted_after/before (RFC 3339).",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true},
	}, listAmountsHandler(getSession))

	mcp.AddTool(s, &mcp.Tool{
		Name:        "get_amount",
		Description: "Get a single amount entry by id.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true},
	}, getAmountHandler(getSession))

	mcp.AddTool(s, &mcp.Tool{
		Name:        "create_amount",
		Description: "Log a numeric amount against a ticket. amounted_at defaults to now if omitted.",
	}, createAmountHandler(getSession))

	mcp.AddTool(s, &mcp.Tool{
		Name:        "update_amount",
		Description: "Partial update of an amount entry.",
	}, updateAmountHandler(getSession))

	mcp.AddTool(s, &mcp.Tool{
		Name:        "delete_amount",
		Description: "Delete an amount entry.",
		Annotations: &mcp.ToolAnnotations{DestructiveHint: new(true)},
	}, deleteAmountHandler(getSession))
}

func listAmountsHandler(getSession getSessionFunc) func(context.Context, *mcp.CallToolRequest, ListAmountsInput) (*mcp.CallToolResult, ListAmountsOutput, error) {
	return func(ctx context.Context, _ *mcp.CallToolRequest, in ListAmountsInput) (*mcp.CallToolResult, ListAmountsOutput, error) {
		if err := requireScope(ctx, "slowmo.read"); err != nil {
			return nil, ListAmountsOutput{}, err
		}

		sess, err := getSession(ctx)
		if err != nil {
			return nil, ListAmountsOutput{}, internalErr(err)
		}

		q := &api.AmountQuery{TicketIds: in.TicketIDs}
		if in.AmountedAfter != "" {
			var ns int64

			ns, err = parseRFC3339(in.AmountedAfter)
			if err != nil {
				return nil, ListAmountsOutput{}, &Error{Code: "invalid_input", Message: err.Error()}
			}

			q.AmountedAfter = ns
		}

		if in.AmountedBefore != "" {
			var ns int64

			ns, err = parseRFC3339(in.AmountedBefore)
			if err != nil {
				return nil, ListAmountsOutput{}, &Error{Code: "invalid_input", Message: err.Error()}
			}

			q.AmountedBefore = ns
		}

		amounts, err := sess.GetAmountsCtx(ctx, q)
		if err != nil {
			return nil, ListAmountsOutput{}, GRPCStatusToMCPError(err)
		}

		out := ListAmountsOutput{Amounts: make([]AmountDTO, 0, len(amounts))}
		for _, a := range amounts {
			out.Amounts = append(out.Amounts, amountToDTO(a))
		}

		return summaryResult(fmt.Sprintf("%d amounts", len(out.Amounts))), out, nil
	}
}

//nolint:dupl // parallel per-resource get-by-id handler; entity/DTO types differ from get_time
func getAmountHandler(getSession getSessionFunc) func(context.Context, *mcp.CallToolRequest, GetAmountInput) (*mcp.CallToolResult, GetAmountOutput, error) {
	return func(ctx context.Context, _ *mcp.CallToolRequest, in GetAmountInput) (*mcp.CallToolResult, GetAmountOutput, error) {
		if err := requireScope(ctx, "slowmo.read"); err != nil {
			return nil, GetAmountOutput{}, err
		}

		sess, err := getSession(ctx)
		if err != nil {
			return nil, GetAmountOutput{}, internalErr(err)
		}

		amounts, err := sess.GetAmountsCtx(ctx, &api.AmountQuery{})
		if err != nil {
			return nil, GetAmountOutput{}, GRPCStatusToMCPError(err)
		}

		for _, a := range amounts {
			if a.GetId() == in.ID {
				return summaryResult(a.GetDescription()), GetAmountOutput{Amount: amountToDTO(a)}, nil
			}
		}

		return nil, GetAmountOutput{}, &Error{Code: "not_found", Message: in.ID}
	}
}

func createAmountHandler(getSession getSessionFunc) func(context.Context, *mcp.CallToolRequest, CreateAmountInput) (*mcp.CallToolResult, CreateAmountOutput, error) {
	return func(ctx context.Context, _ *mcp.CallToolRequest, in CreateAmountInput) (*mcp.CallToolResult, CreateAmountOutput, error) {
		if err := requireScope(ctx, "slowmo.write"); err != nil {
			return nil, CreateAmountOutput{}, err
		}

		sess, err := getSession(ctx)
		if err != nil {
			return nil, CreateAmountOutput{}, internalErr(err)
		}

		amountedAt := time.Now().UTC().UnixNano()

		if in.AmountedAt != "" {
			var ns int64

			ns, err = parseRFC3339(in.AmountedAt)
			if err != nil {
				return nil, CreateAmountOutput{}, &Error{Code: "invalid_input", Message: err.Error()}
			}

			amountedAt = ns
		}

		a := &api.Amount{TicketId: in.TicketID, Amount: in.Amount, AmountedAt: amountedAt, Description: in.Description}
		if err := sess.CreateAmountCtx(ctx, a); err != nil {
			return nil, CreateAmountOutput{}, GRPCStatusToMCPError(err)
		}

		return summaryResult(fmt.Sprintf("added %v", in.Amount)), CreateAmountOutput{Amount: amountToDTO(a)}, nil
	}
}

//nolint:dupl // parallel per-resource update handler; entity/DTO types differ from update_time
func updateAmountHandler(getSession getSessionFunc) func(context.Context, *mcp.CallToolRequest, UpdateAmountInput) (*mcp.CallToolResult, UpdateAmountOutput, error) {
	return func(ctx context.Context, _ *mcp.CallToolRequest, in UpdateAmountInput) (*mcp.CallToolResult, UpdateAmountOutput, error) {
		if err := requireScope(ctx, "slowmo.write"); err != nil {
			return nil, UpdateAmountOutput{}, err
		}

		sess, err := getSession(ctx)
		if err != nil {
			return nil, UpdateAmountOutput{}, internalErr(err)
		}

		all, err := sess.GetAmountsCtx(ctx, &api.AmountQuery{})
		if err != nil {
			return nil, UpdateAmountOutput{}, GRPCStatusToMCPError(err)
		}

		var existing *api.Amount

		for _, a := range all {
			if a.GetId() == in.ID {
				existing = a

				break
			}
		}

		if existing == nil {
			return nil, UpdateAmountOutput{}, &Error{Code: "not_found", Message: in.ID}
		}

		if err := mergeAmountUpdate(existing, in); err != nil {
			return nil, UpdateAmountOutput{}, &Error{Code: "invalid_input", Message: err.Error()}
		}

		if err := sess.UpdateAmountCtx(ctx, existing); err != nil {
			return nil, UpdateAmountOutput{}, GRPCStatusToMCPError(err)
		}

		return summaryResult("updated amount"), UpdateAmountOutput{Amount: amountToDTO(existing)}, nil
	}
}

// mergeAmountUpdate applies the non-nil fields of in onto existing. An explicit
// empty amounted_at string clears the timestamp.
func mergeAmountUpdate(existing *api.Amount, in UpdateAmountInput) error {
	if in.TicketID != nil {
		existing.TicketId = *in.TicketID
	}

	if in.Amount != nil {
		existing.Amount = *in.Amount
	}

	if in.Description != nil {
		existing.Description = *in.Description
	}

	if in.AmountedAt == nil {
		return nil
	}

	if *in.AmountedAt == "" {
		existing.AmountedAt = 0

		return nil
	}

	ns, err := parseRFC3339(*in.AmountedAt)
	if err != nil {
		return err
	}

	existing.AmountedAt = ns

	return nil
}

func deleteAmountHandler(getSession getSessionFunc) func(context.Context, *mcp.CallToolRequest, DeleteAmountInput) (*mcp.CallToolResult, DeleteAmountOutput, error) {
	return func(ctx context.Context, _ *mcp.CallToolRequest, in DeleteAmountInput) (*mcp.CallToolResult, DeleteAmountOutput, error) {
		if err := requireScope(ctx, "slowmo.write"); err != nil {
			return nil, DeleteAmountOutput{}, err
		}

		sess, err := getSession(ctx)
		if err != nil {
			return nil, DeleteAmountOutput{}, internalErr(err)
		}

		if err := sess.DeleteAmountCtx(ctx, &api.Amount{Id: in.ID}); err != nil {
			return nil, DeleteAmountOutput{}, GRPCStatusToMCPError(err)
		}

		return summaryResult("deleted"), DeleteAmountOutput{OK: true}, nil
	}
}
