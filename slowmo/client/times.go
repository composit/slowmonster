package client

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"

	"git.sr.ht/~mr_mattr/slowmonster/api"
)

// TimeClient is the interface to the time API
type TimeClient interface {
	GetTimes(query *api.TimeQuery) ([]*api.Time, error)
	CreateTime(t *api.Time) error
	UpdateTime(t *api.Time) error
	DeleteTime(t *api.Time) error
}

// GetTimes calls the API to get times according
// to query results
func (s *Session) GetTimes(q *api.TimeQuery) ([]*api.Time, error) {
	c := api.NewTimeServClient(s.Conn)

	stream, err := c.GetTimes(context.Background(), q)
	if err != nil {
		return []*api.Time{}, fmt.Errorf("there was an error connecting to the times API: %w", err)
	}

	times := []*api.Time{}

	for {
		t, recvErr := stream.Recv()
		if errors.Is(recvErr, io.EOF) {
			break
		}

		if recvErr != nil {
			return times, fmt.Errorf("there was an error receiving times from the API: %w", recvErr)
		}

		times = append(times, t)
	}

	return times, nil
}

// CreateTime calls the API to create a time
func (s *Session) CreateTime(t *api.Time) error {
	c := api.NewTimeServClient(s.Conn)

	_, err := c.CreateTime(context.Background(), t)
	if err != nil {
		return fmt.Errorf("failed to create time: %w", err)
	}

	return nil
}

// UpdateTime calls the API to update a time
func (s *Session) UpdateTime(t *api.Time) error {
	c := api.NewTimeServClient(s.Conn)

	newT, err := c.UpdateTime(context.Background(), t)
	if err != nil {
		return fmt.Errorf("failed to update time: %w", err)
	}

	slog.DebugContext(context.Background(), "updated time", "time", newT)

	return nil
}

// DeleteTime calls the API to delete a time
func (s *Session) DeleteTime(t *api.Time) error {
	c := api.NewTimeServClient(s.Conn)

	if _, err := c.DeleteTime(context.Background(), t); err != nil {
		return fmt.Errorf("failed to delete time: %w", err)
	}

	return nil
}
