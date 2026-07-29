package client //nolint:dupl // amounts and times are parallel per-resource client wrappers; sharing would obscure each API

import (
	"context"
	"fmt"

	"google.golang.org/protobuf/proto"

	"git.sr.ht/~mr_mattr/slowmonster/api"
)

// TimeClient is the interface to the time API
type TimeClient interface {
	GetTimes(ctx context.Context, query *api.TimeQuery) ([]*api.Time, error)
	CreateTime(ctx context.Context, t *api.Time) error
	UpdateTime(ctx context.Context, t *api.Time) error
	DeleteTime(ctx context.Context, t *api.Time) error
}

// GetTimes calls the API to get times according
// to query results
func (s *Session) GetTimes(ctx context.Context, q *api.TimeQuery) ([]*api.Time, error) {
	stream, err := s.times.GetTimes(ctx, q)
	if err != nil {
		return nil, fmt.Errorf("there was an error connecting to the times API: %w", err)
	}

	return collectStream(stream)
}

// CreateTime calls the API to create a time and mutates `t` in place with
// the server-assigned id, created_at, updated_at.
func (s *Session) CreateTime(ctx context.Context, t *api.Time) error {
	out, err := s.times.CreateTime(ctx, t)
	if err != nil {
		return fmt.Errorf("failed to create time: %w", err)
	}

	proto.Reset(t)
	proto.Merge(t, out)

	return nil
}

// UpdateTime calls the API to update a time and mutates `t` in place with
// the server response (updated_at refresh).
func (s *Session) UpdateTime(ctx context.Context, t *api.Time) error {
	out, err := s.times.UpdateTime(ctx, t)
	if err != nil {
		return fmt.Errorf("failed to update time: %w", err)
	}

	proto.Reset(t)
	proto.Merge(t, out)

	return nil
}

// DeleteTime calls the API to delete a time.
func (s *Session) DeleteTime(ctx context.Context, t *api.Time) error {
	if _, err := s.times.DeleteTime(ctx, t); err != nil {
		return fmt.Errorf("failed to delete time: %w", err)
	}

	return nil
}
