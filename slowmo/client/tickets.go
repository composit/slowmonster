package client

import (
	"context"
	"fmt"
	"log/slog"

	"git.sr.ht/~mr_mattr/slowmonster/api"
)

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
