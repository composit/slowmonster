package api

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"git.sr.ht/~mr_mattr/slowmonster/internal/tickets"
)

// GetAmounts calls the API to get all amounts based
// on query parameters.
func (s *Server) GetAmounts(q *AmountQuery, stream AmountServ_GetAmountsServer) error {
	id, err := getUserIDFromContext(stream.Context())
	if err != nil {
		return err
	}

	aq := aToAmountQuery(q)

	a, err := tickets.GetAmountsByUserID(stream.Context(), id, aq)
	if err != nil {
		return fmt.Errorf("getting amounts by user ID: %w", err)
	}

	for _, n := range a {
		if sendErr := stream.Send(amountToA(&n)); sendErr != nil {
			return fmt.Errorf("sending amount: %w", sendErr)
		}
	}

	return nil
}

// CreateAmount creates a new amount against a ticket.
func (s *Server) CreateAmount(ctx context.Context, m *Amount) (*Amount, error) {
	userID, err := getUserIDFromContext(ctx)
	if err != nil {
		return &Amount{}, err
	}

	newT, err := tickets.CreateAmount(ctx, userID, aToAmount(m))
	if err != nil {
		return &Amount{}, fmt.Errorf("creating amount: %w", err)
	}

	return amountToA(newT), nil
}

// UpdateAmount updates an existing amount record.
func (s *Server) UpdateAmount(ctx context.Context, m *Amount) (*Amount, error) {
	userID, err := getUserIDFromContext(ctx)
	if err != nil {
		return &Amount{}, err
	}

	slog.DebugContext(ctx, "updating amount", "amount", m)

	updT, err := tickets.UpdateAmount(ctx, userID, aToAmount(m))
	if err != nil {
		return &Amount{}, fmt.Errorf("updating amount: %w", err)
	}

	return amountToA(updT), nil
}

func aToAmount(a *Amount) *tickets.Amount {
	m := &tickets.Amount{
		ID:          a.GetId(),
		TicketID:    a.GetTicketId(),
		Description: a.GetDescription(),
		Amount:      a.GetAmount(),
	}

	if a.GetAmountedAt() > 0 {
		s := time.Unix(0, a.GetAmountedAt())
		m.AmountedAt = &s
	}

	return m
}

func amountToA(m *tickets.Amount) *Amount {
	a := &Amount{
		Id:          m.ID,
		TicketId:    m.TicketID,
		Description: m.Description,
		Amount:      m.Amount,
		AmountedAt:  0,
	}

	if m.AmountedAt != nil {
		a.AmountedAt = m.AmountedAt.UnixNano()
	}

	return a
}

func aToAmountQuery(a *AmountQuery) *tickets.AmountQuery {
	m := &tickets.AmountQuery{}

	if a.GetAmountedAfter() > 0 {
		sa := time.Unix(0, a.GetAmountedAfter())
		m.AmountedAfter = &sa
	}

	if a.GetAmountedBefore() > 0 {
		sb := time.Unix(0, a.GetAmountedBefore())
		m.AmountedBefore = &sb
	}

	return m
}
