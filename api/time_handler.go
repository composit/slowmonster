package api

import (
	"context"
	"fmt"
	"time"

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

	for _, n := range t {
		if sendErr := stream.Send(timeToA(&n)); sendErr != nil {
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

	newT, err := tickets.CreateTime(ctx, userID, aToTime(t))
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

	updT, err := tickets.UpdateTime(ctx, userID, aToTime(t))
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

	delT, err := tickets.DeleteTime(ctx, userID, aToTime(t))
	if err != nil {
		return &Time{}, fmt.Errorf("deleting time: %w", err)
	}

	return timeToA(delT), nil
}

func aToTime(a *Time) *tickets.Time {
	t := &tickets.Time{
		ID:          a.GetId(),
		TicketID:    a.GetTicketId(),
		Description: a.GetDescription(),
	}

	if a.GetStartedAt() > 0 {
		s := time.Unix(0, a.GetStartedAt())
		t.StartedAt = &s
	}

	if a.GetBrokeAt() > 0 {
		b := time.Unix(0, a.GetBrokeAt())
		t.BrokeAt = &b
	}

	if a.GetEndedAt() > 0 {
		e := time.Unix(0, a.GetEndedAt())
		t.EndedAt = &e
	}

	return t
}

func timeToA(t *tickets.Time) *Time {
	a := &Time{
		Id:          t.ID,
		TicketId:    t.TicketID,
		Description: t.Description,
		StartedAt:   0,
		BrokeAt:     0,
		EndedAt:     0,
	}

	if t.StartedAt != nil {
		a.StartedAt = t.StartedAt.UnixNano()
	}

	if t.BrokeAt != nil {
		a.BrokeAt = t.BrokeAt.UnixNano()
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
