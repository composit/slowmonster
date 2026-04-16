package client

import (
	"context"
	"errors"
	"fmt"
	"io"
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
	c := api.NewTicketServClient(s.Conn)

	stream, err := c.GetTickets(context.Background(), &api.TicketQuery{})
	if err != nil {
		return []*api.Ticket{}, fmt.Errorf("there was an error connecting to the tickets API: %w", err)
	}

	tickets := []*api.Ticket{}

	for {
		t, recvErr := stream.Recv()
		if errors.Is(recvErr, io.EOF) {
			break
		}

		if recvErr != nil {
			return tickets, fmt.Errorf("there was an error receiving tickets from the API: %w", recvErr)
		}

		tickets = append(tickets, t)
	}

	return tickets, nil
}

// CreateTicket calls the API to create an amount
func (s *Session) CreateTicket(t *api.Ticket) error {
	c := api.NewTicketServClient(s.Conn)

	ticket, err := c.CreateTicket(context.Background(), t)
	if err != nil {
		return fmt.Errorf("failed to create ticket: %w", err)
	}

	slog.DebugContext(context.Background(), "created ticket", "ticket", ticket)

	return nil
}

// UpdateTicket calls the API to update a ticket
func (s *Session) UpdateTicket(t *api.Ticket) error {
	c := api.NewTicketServClient(s.Conn)

	ticket, err := c.UpdateTicket(context.Background(), t)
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
	c := api.NewTicketServClient(s.Conn)

	protoOrders := make([]*api.TicketPriorityOrder, len(orders))
	for i, o := range orders {
		protoOrders[i] = &api.TicketPriorityOrder{
			TicketId: o.TicketID,
			Priority: o.Priority,
			Order:    o.Order,
		}
	}

	_, err := c.ReorderTickets(context.Background(), &api.ReorderTicketsRequest{
		TicketOrders: protoOrders,
		ClearIds:     clearIDs,
	})
	if err != nil {
		return fmt.Errorf("failed to reorder tickets: %w", err)
	}

	return nil
}
