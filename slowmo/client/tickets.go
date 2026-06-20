package client

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"git.sr.ht/~mr_mattr/slowmonster/api"
)

// ErrDeleteTicketUnimplemented is returned by DeleteTicketCtx because the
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
	GetTickets() ([]*api.Ticket, error)
	CreateTicket(ticket *api.Ticket) error
	UpdateTicket(ticket *api.Ticket) error
	DeleteTicket(ticket *api.Ticket) error
	ReorderTickets(orders []TicketOrder, clearIDs []string) error
}

// GetTickets calls the API to get tickets for the current user
func (s *Session) GetTickets() ([]*api.Ticket, error) {
	stream, err := s.tickets.GetTickets(context.Background(), &api.TicketQuery{})
	if err != nil {
		return nil, fmt.Errorf("there was an error connecting to the tickets API: %w", err)
	}

	return collectStream(stream)
}

// GetTicketsCtx is GetTickets but honors the caller's context.
func (s *Session) GetTicketsCtx(ctx context.Context) ([]*api.Ticket, error) {
	stream, err := s.tickets.GetTickets(ctx, &api.TicketQuery{})
	if err != nil {
		return nil, fmt.Errorf("there was an error connecting to the tickets API: %w", err)
	}

	return collectStream(stream)
}

// SearchTicketsCtx returns the user's non-closed tickets matching a full-text
// query, ranked by relevance and capped at limit (0 = server default). The
// highlighted snippets that SearchTickets computes server-side are not carried
// over gRPC; callers that need them must query the tickets package directly.
func (s *Session) SearchTicketsCtx(ctx context.Context, query string, limit int) ([]*api.Ticket, error) {
	stream, err := s.tickets.GetTickets(ctx, &api.TicketQuery{
		Search: query,
		Limit:  int32(limit), //nolint:gosec // limit is a small positive result count, well within int32 range
	})
	if err != nil {
		return nil, fmt.Errorf("there was an error connecting to the tickets API: %w", err)
	}

	return collectStream(stream)
}

// CreateTicketCtx is CreateTicket but honors the caller's context and
// returns the server-assigned Ticket (including id, created_at, updated_at).
func (s *Session) CreateTicketCtx(ctx context.Context, t *api.Ticket) (*api.Ticket, error) {
	out, err := s.tickets.CreateTicket(ctx, t)
	if err != nil {
		return nil, fmt.Errorf("failed to create ticket: %w", err)
	}

	return out, nil
}

// UpdateTicketCtx is UpdateTicket but honors the caller's context and
// returns the persisted Ticket.
func (s *Session) UpdateTicketCtx(ctx context.Context, t *api.Ticket) (*api.Ticket, error) {
	out, err := s.tickets.UpdateTicket(ctx, t)
	if err != nil {
		return nil, fmt.Errorf("failed to update ticket: %w", err)
	}

	return out, nil
}

// ReorderTicketsCtx is ReorderTickets but honors the caller's context.
func (s *Session) ReorderTicketsCtx(ctx context.Context, orders []TicketOrder, clearIDs []string) error {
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

// DeleteTicketCtx is DeleteTicket but honors the caller's context. The
// upstream gRPC API has no DeleteTicket method, so this returns an
// unimplemented error that the MCP tool surfaces honestly.
func (s *Session) DeleteTicketCtx(_ context.Context, _ *api.Ticket) error {
	return ErrDeleteTicketUnimplemented
}

// CreateTicket calls the API to create an amount
func (s *Session) CreateTicket(t *api.Ticket) error {
	ticket, err := s.tickets.CreateTicket(context.Background(), t)
	if err != nil {
		return fmt.Errorf("failed to create ticket: %w", err)
	}

	slog.DebugContext(context.Background(), "created ticket", "ticket", ticket)

	return nil
}

// UpdateTicket calls the API to update a ticket
func (s *Session) UpdateTicket(t *api.Ticket) error {
	ticket, err := s.tickets.UpdateTicket(context.Background(), t)
	if err != nil {
		return fmt.Errorf("failed to update ticket: %w", err)
	}

	slog.DebugContext(context.Background(), "updated ticket", "ticket", ticket)

	return nil
}

// DeleteTicket calls the API to delete an amount
//
//nolint:godox // known improvement
func (s *Session) DeleteTicket(_ *api.Ticket) error {
	// TODO: implement this method
	return nil
}

// ReorderTickets calls the API to reorder ticket priorities and orders.
func (s *Session) ReorderTickets(orders []TicketOrder, clearIDs []string) error {
	protoOrders := make([]*api.TicketPriorityOrder, len(orders))
	for i, o := range orders {
		protoOrders[i] = &api.TicketPriorityOrder{
			TicketId: o.TicketID,
			Priority: o.Priority,
			Order:    o.Order,
		}
	}

	_, err := s.tickets.ReorderTickets(context.Background(), &api.ReorderTicketsRequest{
		TicketOrders: protoOrders,
		ClearIds:     clearIDs,
	})
	if err != nil {
		return fmt.Errorf("failed to reorder tickets: %w", err)
	}

	return nil
}
