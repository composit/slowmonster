package api

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"git.sr.ht/~mr_mattr/slowmonster/internal/keys"
	"git.sr.ht/~mr_mattr/slowmonster/internal/tickets"
)

var (
	// ErrMissingUserID is returned when the user ID is not present in the request context.
	ErrMissingUserID = errors.New("missing user id in request context")
	// ErrWrongUserIDType is returned when the user ID in the context is not a uuid.UUID.
	ErrWrongUserIDType = errors.New("request user id is of wrong type")
)

// GetTickets lists a user's tickets, streaming whichever set the query selects
// (see selectTickets for the filter precedence).
func (s *Server) GetTickets(q *TicketQuery, stream TicketServ_GetTicketsServer) error {
	ctx := stream.Context()

	id, err := getUserIDFromContext(ctx)
	if err != nil {
		return err
	}

	t, err := selectTickets(ctx, id, q)
	if err != nil {
		return err
	}

	for i := range t {
		if sendErr := stream.Send(ticketToA(&t[i])); sendErr != nil {
			return fmt.Errorf("sending ticket: %w", sendErr)
		}
	}

	return nil
}

// selectTickets resolves a query to the tickets it asks for, applying filters
// in precedence order: a closed_at bound returns only closed tickets in that
// range, newest first; otherwise a non-empty search string returns only
// non-closed tickets matching that full-text query, ranked by relevance;
// otherwise all of the user's tickets.
func selectTickets(ctx context.Context, userID uuid.UUID, q *TicketQuery) ([]tickets.Ticket, error) {
	if q.GetClosedAfter() > 0 || q.GetClosedBefore() > 0 {
		closed, err := tickets.GetClosedTicketsByUserID(ctx, userID, aToTicketQuery(q))
		if err != nil {
			return nil, fmt.Errorf("getting closed tickets: %w", err)
		}

		return closed, nil
	}

	if search := q.GetSearch(); search != "" {
		results, err := tickets.SearchTickets(ctx, userID, search, int(q.GetLimit()))
		if err != nil {
			return nil, fmt.Errorf("searching tickets: %w", err)
		}

		// The highlighted snippets on SearchResult are not part of the gRPC
		// Ticket message, so only the embedded ticket carries over.
		matched := make([]tickets.Ticket, len(results))
		for i := range results {
			matched[i] = results[i].Ticket
		}

		return matched, nil
	}

	t, err := tickets.GetTicketsByUserID(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("getting tickets by user ID: %w", err)
	}

	return t, nil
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

// mapTicketError maps known ticket-domain sentinels to gRPC status codes with a
// clean message; unknown errors are wrapped with the op context. nil -> nil.
func mapTicketError(op string, err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, tickets.ErrCycleDetected):
		return status.Errorf(codes.InvalidArgument, "%v", err)
	case errors.Is(err, tickets.ErrTicketNotOwned):
		return status.Errorf(codes.NotFound, "one or more tickets were not found or not owned by you")
	case errors.Is(err, tickets.ErrNoTickets):
		return status.Errorf(codes.InvalidArgument, "%v", err)
	default:
		return fmt.Errorf("%s: %w", op, err)
	}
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
		return &Ticket{}, mapTicketError("updating ticket", err)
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

// aToTicketQuery converts the protobuf query's closed_at bounds into the
// domain query type. A bound of 0 means "unset" and stays nil.
func aToTicketQuery(a *TicketQuery) *tickets.TicketQuery {
	q := &tickets.TicketQuery{}

	if a.GetClosedAfter() > 0 {
		ca := time.Unix(0, a.GetClosedAfter())
		q.ClosedAfter = &ca
	}

	if a.GetClosedBefore() > 0 {
		cb := time.Unix(0, a.GetClosedBefore())
		q.ClosedBefore = &cb
	}

	return q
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
		Priority:        a.Priority,
		ParentID:        parentID,
		Order:           a.Order,
		RecurrenceCount: a.RecurrenceCount,
		RecurrenceUnit:  a.RecurrenceUnit,
		ClosedAt:        nanoToTimePtr(a.ClosedAt),
		CompletedAt:     nanoToTimePtr(a.CompletedAt),
		StartTime:       nanoToTimePtr(a.StartTime),
		StartTimeAnchor: nanoToTimePtr(a.StartTimeAnchor),
	}

	return t, nil
}

func ticketToA(t *tickets.Ticket) *Ticket {
	a := &Ticket{
		Id:              t.ID.String(),
		Description:     t.Description,
		Notes:           t.Notes,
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

	if t.StartTimeAnchor != nil {
		sta := t.StartTimeAnchor.UnixNano()
		a.StartTimeAnchor = &sta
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

// ReparentTickets moves a set of tickets under a new parent (or to the root).
func (s *Server) ReparentTickets(ctx context.Context, req *ReparentTicketsRequest) (*ReparentTicketsResponse, error) {
	userID, err := getUserIDFromContext(ctx)
	if err != nil {
		return nil, err
	}

	ids, err := parseUUIDs(req.GetIds())
	if err != nil {
		return nil, fmt.Errorf("parsing ticket ids: %w", err)
	}

	var parentID *uuid.UUID

	if p := req.GetParentId(); p != "" {
		pid, perr := uuid.Parse(p)
		if perr != nil {
			return nil, fmt.Errorf("parsing parent id %q: %w", p, perr)
		}

		parentID = &pid
	}

	moved, err := tickets.ReparentTickets(ctx, userID, ids, parentID)
	if err != nil {
		return nil, mapTicketError("reparenting tickets", err)
	}

	out := make([]*Ticket, len(moved))
	for i := range moved {
		out[i] = ticketToA(&moved[i])
	}

	return &ReparentTicketsResponse{Tickets: out}, nil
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
