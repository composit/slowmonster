package api

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"

	"git.sr.ht/~mr_mattr/slowmonster/internal/keys"
	"git.sr.ht/~mr_mattr/slowmonster/internal/tickets"
)

var (
	// ErrMissingUserID is returned when the user ID is not present in the request context.
	ErrMissingUserID = errors.New("missing user id in request context")
	// ErrWrongUserIDType is returned when the user ID in the context is not a uuid.UUID.
	ErrWrongUserIDType = errors.New("request user id is of wrong type")
)

// GetTickets lists a user's tickets. When the query carries a non-empty search
// string, it returns only non-closed tickets matching that full-text query,
// ranked by relevance; otherwise it returns all of the user's tickets.
func (s *Server) GetTickets(q *TicketQuery, stream TicketServ_GetTicketsServer) error {
	ctx := stream.Context()

	id, err := getUserIDFromContext(ctx)
	if err != nil {
		return err
	}

	if search := q.GetSearch(); search != "" {
		results, searchErr := tickets.SearchTickets(ctx, id, search, int(q.GetLimit()))
		if searchErr != nil {
			return fmt.Errorf("searching tickets: %w", searchErr)
		}

		for i := range results {
			if sendErr := stream.Send(ticketToA(&results[i].Ticket)); sendErr != nil {
				return fmt.Errorf("sending ticket: %w", sendErr)
			}
		}

		return nil
	}

	t, err := tickets.GetTicketsByUserID(ctx, id)
	if err != nil {
		return fmt.Errorf("getting tickets by user ID: %w", err)
	}

	for i := range t {
		if sendErr := stream.Send(ticketToA(&t[i])); sendErr != nil {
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

	ticket, err := aToTicket(t)
	if err != nil {
		return &Ticket{}, fmt.Errorf("parsing ticket: %w", err)
	}

	newT, err := tickets.CreateTicket(ctx, userID, ticket)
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

	ticket, err := aToTicket(t)
	if err != nil {
		return &Ticket{}, fmt.Errorf("parsing ticket: %w", err)
	}

	updT, err := tickets.UpdateTicket(ctx, userID, ticket)
	if err != nil {
		return &Ticket{}, fmt.Errorf("updating ticket: %w", err)
	}

	return ticketToA(updT), nil
}

func nanoToTimePtr(ns *int64) *time.Time {
	if ns == nil {
		return nil
	}

	t := time.Unix(0, *ns)

	return &t
}

func aToTicket(a *Ticket) (*tickets.Ticket, error) {
	var id uuid.UUID

	if a.GetId() != "" {
		var err error

		id, err = uuid.Parse(a.GetId())
		if err != nil {
			return nil, fmt.Errorf("parsing ticket id: %w", err)
		}
	}

	var parentID *uuid.UUID

	if a.ParentId != nil {
		p, err := uuid.Parse(a.GetParentId())
		if err != nil {
			return nil, fmt.Errorf("parsing parent id: %w", err)
		}

		parentID = &p
	}

	t := &tickets.Ticket{
		ID:              id,
		Description:     a.GetDescription(),
		Notes:           a.GetNotes(),
		DaysInWeek:      float32(a.GetDaysInWeek()),
		Priority:        a.Priority,
		ParentID:        parentID,
		Order:           a.Order,
		RecurrenceCount: a.RecurrenceCount,
		RecurrenceUnit:  a.RecurrenceUnit,
		ClosedAt:        nanoToTimePtr(a.ClosedAt),
		CompletedAt:     nanoToTimePtr(a.CompletedAt),
		StartTime:       nanoToTimePtr(a.StartTime),
		DueDate:         nanoToTimePtr(a.DueDate),
		StartTimeAnchor: nanoToTimePtr(a.StartTimeAnchor),
		DueDateAnchor:   nanoToTimePtr(a.DueDateAnchor),
	}

	return t, nil
}

func ticketToA(t *tickets.Ticket) *Ticket {
	a := &Ticket{
		Id:              t.ID.String(),
		Description:     t.Description,
		Notes:           t.Notes,
		DaysInWeek:      float64(t.DaysInWeek),
		Priority:        t.Priority,
		CreatedAt:       t.CreatedAt.UnixNano(),
		UpdatedAt:       t.UpdatedAt.UnixNano(),
		Order:           t.Order,
		RecurrenceCount: t.RecurrenceCount,
		RecurrenceUnit:  t.RecurrenceUnit,
	}

	if t.ParentID != nil {
		s := t.ParentID.String()
		a.ParentId = &s
	}

	if t.ClosedAt != nil {
		closedAt := t.ClosedAt.UnixNano()
		a.ClosedAt = &closedAt
	}

	if t.CompletedAt != nil {
		completedAt := t.CompletedAt.UnixNano()
		a.CompletedAt = &completedAt
	}

	if t.StartTime != nil {
		st := t.StartTime.UnixNano()
		a.StartTime = &st
	}

	if t.DueDate != nil {
		dd := t.DueDate.UnixNano()
		a.DueDate = &dd
	}

	if t.StartTimeAnchor != nil {
		sta := t.StartTimeAnchor.UnixNano()
		a.StartTimeAnchor = &sta
	}

	if t.DueDateAnchor != nil {
		dda := t.DueDateAnchor.UnixNano()
		a.DueDateAnchor = &dda
	}

	return a
}

// ReorderTickets sets priorities and orders for tickets based on grouped lists.
func (s *Server) ReorderTickets(ctx context.Context, req *ReorderTicketsRequest) (*ReorderTicketsResponse, error) {
	userID, err := getUserIDFromContext(ctx)
	if err != nil {
		return nil, err
	}

	items, err := parseReorderItems(req.GetTicketOrders())
	if err != nil {
		return nil, fmt.Errorf("parsing ticket orders: %w", err)
	}

	clearIDs, err := parseUUIDs(req.GetClearIds())
	if err != nil {
		return nil, fmt.Errorf("parsing clear ticket IDs: %w", err)
	}

	if err := tickets.ReorderTickets(ctx, userID, items, clearIDs); err != nil {
		return nil, fmt.Errorf("reordering tickets: %w", err)
	}

	return &ReorderTicketsResponse{}, nil
}

func parseReorderItems(orders []*TicketPriorityOrder) ([]tickets.TicketReorderItem, error) {
	items := make([]tickets.TicketReorderItem, len(orders))

	for i, o := range orders {
		id, err := uuid.Parse(o.GetTicketId())
		if err != nil {
			return nil, fmt.Errorf("parsing UUID %q: %w", o.GetTicketId(), err)
		}

		items[i] = tickets.TicketReorderItem{
			ID:       id,
			Priority: o.GetPriority(),
			Order:    o.GetOrder(),
		}
	}

	return items, nil
}

func parseUUIDs(strs []string) ([]uuid.UUID, error) {
	ids := make([]uuid.UUID, len(strs))

	for i, s := range strs {
		id, err := uuid.Parse(s)
		if err != nil {
			return nil, fmt.Errorf("parsing UUID %q: %w", s, err)
		}

		ids[i] = id
	}

	return ids, nil
}

func getUserIDFromContext(ctx context.Context) (uuid.UUID, error) {
	id := ctx.Value(keys.UserID{})
	if id == nil {
		return uuid.Nil, ErrMissingUserID
	}

	uid, ok := id.(uuid.UUID)
	if !ok {
		return uuid.Nil, fmt.Errorf("%w: %[2]v is of type %[2]T", ErrWrongUserIDType, id)
	}

	return uid, nil
}
