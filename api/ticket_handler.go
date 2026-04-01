package api

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"git.sr.ht/~mr_mattr/slowmonster/internal/keys"
	"git.sr.ht/~mr_mattr/slowmonster/internal/tickets"
)

var (
	// ErrMissingUserID is returned when the user ID is not present in the request context.
	ErrMissingUserID = errors.New("missing user id in request context")
	// ErrWrongUserIDType is returned when the user ID in the context is not an int64.
	ErrWrongUserIDType = errors.New("request user id is of wrong type")
)

// GetTickets lists a user's tickets.
func (s *Server) GetTickets(_ *TicketQuery, stream TicketServ_GetTicketsServer) error {
	id, err := getUserIDFromContext(stream.Context())
	if err != nil {
		return err
	}

	t, err := tickets.GetTicketsByUserID(stream.Context(), id)
	if err != nil {
		return fmt.Errorf("getting tickets by user ID: %w", err)
	}

	for _, n := range t {
		if sendErr := stream.Send(ticketToA(&n)); sendErr != nil {
			return fmt.Errorf("sending ticket: %w", sendErr)
		}
	}

	return nil
}

// CreateTicket creates a new ticket.
func (s *Server) CreateTicket(ctx context.Context, t *Ticket) (*Ticket, error) {
	userID, err := getUserIDFromContext(ctx)
	if err != nil {
		return &Ticket{}, err
	}

	newT, err := tickets.CreateTicket(ctx, userID, aToTicket(t))
	if err != nil {
		return &Ticket{}, fmt.Errorf("creating ticket: %w", err)
	}

	return ticketToA(newT), nil
}

// UpdateTicket updates an existing ticket.
func (s *Server) UpdateTicket(ctx context.Context, t *Ticket) (*Ticket, error) {
	userID, err := getUserIDFromContext(ctx)
	if err != nil {
		return &Ticket{}, err
	}

	slog.DebugContext(ctx, "updating ticket", "ticket", t)

	updT, err := tickets.UpdateTicket(ctx, userID, aToTicket(t))
	if err != nil {
		return &Ticket{}, fmt.Errorf("updating ticket: %w", err)
	}

	return ticketToA(updT), nil
}

func aToTicket(a *Ticket) *tickets.Ticket {
	t := &tickets.Ticket{
		ID:          a.GetId(),
		Description: a.GetDescription(),
		Notes:       a.GetNotes(),
		DaysInWeek:  float32(a.GetDaysInWeek()),
		Priority:    a.GetPriority(),
		ParentID:    a.ParentId,
	}

	if a.ClosedAt != nil {
		c := time.Unix(0, a.GetClosedAt())
		t.ClosedAt = &c
	}

	if a.StartTime != nil {
		st := time.Unix(0, a.GetStartTime())
		t.StartTime = &st
	}

	if a.DueDate != nil {
		dd := time.Unix(0, a.GetDueDate())
		t.DueDate = &dd
	}

	return t
}

func ticketToA(t *tickets.Ticket) *Ticket {
	a := &Ticket{
		Id:          t.ID,
		Description: t.Description,
		Notes:       t.Notes,
		DaysInWeek:  float64(t.DaysInWeek),
		Priority:    t.Priority,
		ParentId:    t.ParentID,
	}

	if t.ClosedAt != nil {
		closedAt := t.ClosedAt.UnixNano()
		a.ClosedAt = &closedAt
	}

	if t.StartTime != nil {
		st := t.StartTime.UnixNano()
		a.StartTime = &st
	}

	if t.DueDate != nil {
		dd := t.DueDate.UnixNano()
		a.DueDate = &dd
	}

	return a
}

func getUserIDFromContext(ctx context.Context) (int64, error) {
	id := ctx.Value(keys.UserID{})
	if id == nil {
		return 0, ErrMissingUserID
	}

	idi, ok := id.(int64)
	if !ok {
		return 0, fmt.Errorf("%w: %[2]v is of type %[2]T", ErrWrongUserIDType, id)
	}

	return idi, nil
}
