package api

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"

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

	for i := range a {
		if sendErr := stream.Send(amountToA(&a[i])); sendErr != nil {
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

	amount, err := aToAmount(m)
	if err != nil {
		return &Amount{}, fmt.Errorf("parsing amount: %w", err)
	}

	newT, err := tickets.CreateAmount(ctx, userID, amount)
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

	amount, err := aToAmount(m)
	if err != nil {
		return &Amount{}, fmt.Errorf("parsing amount: %w", err)
	}

	updT, err := tickets.UpdateAmount(ctx, userID, amount)
	if err != nil {
		return &Amount{}, fmt.Errorf("updating amount: %w", err)
	}

	return amountToA(updT), nil
}

// DeleteAmount deletes an existing amount record.
func (s *Server) DeleteAmount(ctx context.Context, m *Amount) (*Amount, error) {
	userID, err := getUserIDFromContext(ctx)
	if err != nil {
		return &Amount{}, err
	}

	amount, err := aToAmount(m)
	if err != nil {
		return &Amount{}, fmt.Errorf("parsing amount: %w", err)
	}

	delA, err := tickets.DeleteAmount(ctx, userID, amount)
	if err != nil {
		return &Amount{}, fmt.Errorf("deleting amount: %w", err)
	}

	return amountToA(delA), nil
}

func aToAmount(a *Amount) (*tickets.Amount, error) {
	var id uuid.UUID

	if a.GetId() != "" {
		var err error

		id, err = uuid.Parse(a.GetId())
		if err != nil {
			return nil, fmt.Errorf("parsing amount id: %w", err)
		}
	}

	var ticketID uuid.UUID

	if a.GetTicketId() != "" {
		var err error

		ticketID, err = uuid.Parse(a.GetTicketId())
		if err != nil {
			return nil, fmt.Errorf("parsing ticket id: %w", err)
		}
	}

	m := &tickets.Amount{
		ID:          id,
		TicketID:    ticketID,
		Description: a.GetDescription(),
		Amount:      a.GetAmount(),
	}

	if a.GetAmountedAt() > 0 {
		s := time.Unix(0, a.GetAmountedAt())
		m.AmountedAt = &s
	}

	return m, nil
}

func amountToA(m *tickets.Amount) *Amount {
	a := &Amount{
		Id:          m.ID.String(),
		TicketId:    m.TicketID.String(),
		Description: m.Description,
		Amount:      m.Amount,
		AmountedAt:  0,
		CreatedAt:   m.CreatedAt.UnixNano(),
		UpdatedAt:   m.UpdatedAt.UnixNano(),
	}

	if m.AmountedAt != nil {
		a.AmountedAt = m.AmountedAt.UnixNano()
	}

	return a
}

func aToAmountQuery(a *AmountQuery) *tickets.AmountQuery {
	m := &tickets.AmountQuery{}

	for _, id := range a.GetTicketIds() {
		if parsed, err := uuid.Parse(id); err == nil {
			m.TicketIDs = append(m.TicketIDs, parsed)
		}
	}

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
