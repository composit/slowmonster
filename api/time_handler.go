package api

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"

	"git.sr.ht/~mr_mattr/slowmonster/internal/tickets"
)

// GetTimes lists the recorded times according to a query.
func (s *Server) GetTimes(q *TimeQuery, stream TimeServ_GetTimesServer) error {
	id, err := getUserIDFromContext(stream.Context())
	if err != nil {
		return err
	}

	tq := aToTimeQuery(q)

	t, err := tickets.GetTimesByUserID(stream.Context(), id, tq)
	if err != nil {
		return fmt.Errorf("getting times by user ID: %w", err)
	}

	for i := range t {
		if sendErr := stream.Send(timeToA(&t[i])); sendErr != nil {
			return fmt.Errorf("sending time: %w", sendErr)
		}
	}

	return nil
}

// CreateTime creates a new time against a ticket.
func (s *Server) CreateTime(ctx context.Context, t *Time) (*Time, error) {
	userID, err := getUserIDFromContext(ctx)
	if err != nil {
		return &Time{}, err
	}

	timeRecord, err := aToTime(t)
	if err != nil {
		return &Time{}, fmt.Errorf("parsing time: %w", err)
	}

	newT, err := tickets.CreateTime(ctx, userID, timeRecord)
	if err != nil {
		return &Time{}, fmt.Errorf("creating time: %w", err)
	}

	return timeToA(newT), nil
}

// UpdateTime updates an existing time record.
func (s *Server) UpdateTime(ctx context.Context, t *Time) (*Time, error) {
	userID, err := getUserIDFromContext(ctx)
	if err != nil {
		return &Time{}, err
	}

	timeRecord, err := aToTime(t)
	if err != nil {
		return &Time{}, fmt.Errorf("parsing time: %w", err)
	}

	updT, err := tickets.UpdateTime(ctx, userID, timeRecord)
	if err != nil {
		return &Time{}, fmt.Errorf("updating time: %w", err)
	}

	return timeToA(updT), nil
}

// DeleteTime deletes an existing time record.
func (s *Server) DeleteTime(ctx context.Context, t *Time) (*Time, error) {
	userID, err := getUserIDFromContext(ctx)
	if err != nil {
		return &Time{}, err
	}

	timeRecord, err := aToTime(t)
	if err != nil {
		return &Time{}, fmt.Errorf("parsing time: %w", err)
	}

	delT, err := tickets.DeleteTime(ctx, userID, timeRecord)
	if err != nil {
		return &Time{}, fmt.Errorf("deleting time: %w", err)
	}

	return timeToA(delT), nil
}

func aToTime(a *Time) (*tickets.Time, error) {
	var id uuid.UUID

	if a.GetId() != "" {
		var err error

		id, err = uuid.Parse(a.GetId())
		if err != nil {
			return nil, fmt.Errorf("parsing time id: %w", err)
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

	t := &tickets.Time{
		ID:       id,
		TicketID: ticketID,
	}

	if a.GetStartedAt() > 0 {
		s := time.Unix(0, a.GetStartedAt())
		t.StartedAt = &s
	}

	if a.GetEndedAt() > 0 {
		e := time.Unix(0, a.GetEndedAt())
		t.EndedAt = &e
	}

	return t, nil
}

func timeToA(t *tickets.Time) *Time {
	a := &Time{
		Id:          t.ID.String(),
		TicketId:    t.TicketID.String(),
		Description: t.Description,
		StartedAt:   0,
		EndedAt:     0,
		CreatedAt:   t.CreatedAt.UnixNano(),
		UpdatedAt:   t.UpdatedAt.UnixNano(),
	}

	if t.StartedAt != nil {
		a.StartedAt = t.StartedAt.UnixNano()
	}

	if t.EndedAt != nil {
		a.EndedAt = t.EndedAt.UnixNano()
	}

	return a
}

func aToTimeQuery(a *TimeQuery) *tickets.TimeQuery {
	t := &tickets.TimeQuery{
		OmitEnded: a.GetOmitEnded(),
	}

	for _, id := range a.GetTicketIds() {
		if parsed, err := uuid.Parse(id); err == nil {
			t.TicketIDs = append(t.TicketIDs, parsed)
		}
	}

	if a.GetStartedAfter() > 0 {
		sa := time.Unix(0, a.GetStartedAfter())
		t.StartedAfter = &sa
	}

	if a.GetStartedBefore() > 0 {
		sb := time.Unix(0, a.GetStartedBefore())
		t.StartedBefore = &sb
	}

	return t
}
