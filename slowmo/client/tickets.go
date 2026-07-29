package client

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"git.sr.ht/~mr_mattr/slowmonster/api"
)

// ErrDeleteTicketUnimplemented is returned by DeleteTicket because the
// upstream gRPC API has no DeleteTicket method.
var ErrDeleteTicketUnimplemented = errors.New("DeleteTicket is not implemented in the slowmonster server")

// TicketOrder holds the priority and order to assign to a single ticket during reorder.
type TicketOrder struct {
	TicketID string
	Priority int64
	Order    int64
}

// TicketClient is the interface to the tickets api
type TicketClient interface {
	GetTickets(ctx context.Context) ([]*api.Ticket, error)
	CreateTicket(ctx context.Context, ticket *api.Ticket) (*api.Ticket, error)
	UpdateTicket(ctx context.Context, ticket *api.Ticket) (*api.Ticket, error)
	DeleteTicket(ctx context.Context, ticket *api.Ticket) error
	ReorderTickets(ctx context.Context, orders []TicketOrder, clearIDs []string) error
}

// GetTickets calls the API to get tickets for the current user
func (s *Session) GetTickets(ctx context.Context) ([]*api.Ticket, error) {
	stream, err := s.tickets.GetTickets(ctx, &api.TicketQuery{})
	if err != nil {
		return nil, fmt.Errorf("there was an error connecting to the tickets API: %w", err)
	}

	return collectStream(stream)
}

// GetTicketsCtx is a deprecated alias for GetTickets.
//
// Deprecated: use GetTickets.
func (s *Session) GetTicketsCtx(ctx context.Context) ([]*api.Ticket, error) {
	return s.GetTickets(ctx)
}

// SearchTickets returns the user's non-closed tickets matching a full-text
// query, ranked by relevance and capped at limit (0 = server default). The
// highlighted snippets that the server computes are not carried over gRPC;
// callers that need them must query the tickets package directly.
func (s *Session) SearchTickets(ctx context.Context, query string, limit int) ([]*api.Ticket, error) {
	stream, err := s.tickets.GetTickets(ctx, &api.TicketQuery{
		Search: query,
		Limit:  int32(limit), //nolint:gosec // limit is a small positive result count, well within int32 range
	})
	if err != nil {
		return nil, fmt.Errorf("there was an error connecting to the tickets API: %w", err)
	}

	return collectStream(stream)
}

// SearchTicketsCtx is a deprecated alias for SearchTickets.
//
// Deprecated: use SearchTickets.
func (s *Session) SearchTicketsCtx(ctx context.Context, query string, limit int) ([]*api.Ticket, error) {
	return s.SearchTickets(ctx, query, limit)
}

// CreateTicket calls the API to create a ticket and returns the
// server-assigned Ticket (including id, created_at, updated_at).
func (s *Session) CreateTicket(ctx context.Context, t *api.Ticket) (*api.Ticket, error) {
	out, err := s.tickets.CreateTicket(ctx, t)
	if err != nil {
		return nil, fmt.Errorf("failed to create ticket: %w", err)
	}

	slog.DebugContext(ctx, "created ticket", "ticket", out)

	return out, nil
}

// CreateTicketCtx is a deprecated alias for CreateTicket.
//
// Deprecated: use CreateTicket.
func (s *Session) CreateTicketCtx(ctx context.Context, t *api.Ticket) (*api.Ticket, error) {
	return s.CreateTicket(ctx, t)
}

// UpdateTicket calls the API to update a ticket and returns the persisted
// Ticket.
func (s *Session) UpdateTicket(ctx context.Context, t *api.Ticket) (*api.Ticket, error) {
	out, err := s.tickets.UpdateTicket(ctx, t)
	if err != nil {
		return nil, fmt.Errorf("failed to update ticket: %w", err)
	}

	slog.DebugContext(ctx, "updated ticket", "ticket", out)

	return out, nil
}

// UpdateTicketCtx is a deprecated alias for UpdateTicket.
//
// Deprecated: use UpdateTicket.
func (s *Session) UpdateTicketCtx(ctx context.Context, t *api.Ticket) (*api.Ticket, error) {
	return s.UpdateTicket(ctx, t)
}

// ReorderTickets calls the API to reorder ticket priorities and orders.
func (s *Session) ReorderTickets(ctx context.Context, orders []TicketOrder, clearIDs []string) error {
	protoOrders := make([]*api.TicketPriorityOrder, len(orders))
	for i, o := range orders {
		protoOrders[i] = &api.TicketPriorityOrder{
			TicketId: o.TicketID,
			Priority: o.Priority,
			Order:    o.Order,
		}
	}

	_, err := s.tickets.ReorderTickets(ctx, &api.ReorderTicketsRequest{
		TicketOrders: protoOrders,
		ClearIds:     clearIDs,
	})
	if err != nil {
		return fmt.Errorf("failed to reorder tickets: %w", err)
	}

	return nil
}

// ReorderTicketsCtx is a deprecated alias for ReorderTickets.
//
// Deprecated: use ReorderTickets.
func (s *Session) ReorderTicketsCtx(ctx context.Context, orders []TicketOrder, clearIDs []string) error {
	return s.ReorderTickets(ctx, orders, clearIDs)
}

// DeleteTicket would call the API to delete a ticket, but the upstream gRPC
// API has no DeleteTicket method, so this returns an unimplemented error
// that callers surface honestly.
func (s *Session) DeleteTicket(_ context.Context, _ *api.Ticket) error {
	return ErrDeleteTicketUnimplemented
}

// DeleteTicketCtx is a deprecated alias for DeleteTicket.
//
// Deprecated: use DeleteTicket.
func (s *Session) DeleteTicketCtx(ctx context.Context, t *api.Ticket) error {
	return s.DeleteTicket(ctx, t)
}
