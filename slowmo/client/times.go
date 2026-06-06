package client //nolint:dupl // amounts and times are parallel per-resource client wrappers; sharing would obscure each API

import (
	"context"
	"fmt"
	"log/slog"

	"google.golang.org/protobuf/proto"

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
	stream, err := s.times.GetTimes(context.Background(), q)
	if err != nil {
		return nil, fmt.Errorf("there was an error connecting to the times API: %w", err)
	}

	return collectStream(stream)
}

// CreateTime calls the API to create a time
func (s *Session) CreateTime(t *api.Time) error {
	_, err := s.times.CreateTime(context.Background(), t)
	if err != nil {
		return fmt.Errorf("failed to create time: %w", err)
	}

	return nil
}

// UpdateTime calls the API to update a time
func (s *Session) UpdateTime(t *api.Time) error {
	newT, err := s.times.UpdateTime(context.Background(), t)
	if err != nil {
		return fmt.Errorf("failed to update time: %w", err)
	}

	slog.DebugContext(context.Background(), "updated time", "time", newT)

	return nil
}

// DeleteTime calls the API to delete a time
func (s *Session) DeleteTime(t *api.Time) error {
	if _, err := s.times.DeleteTime(context.Background(), t); err != nil {
		return fmt.Errorf("failed to delete time: %w", err)
	}

	return nil
}

// GetTimesCtx is GetTimes but honors the caller's context.
func (s *Session) GetTimesCtx(ctx context.Context, q *api.TimeQuery) ([]*api.Time, error) {
	stream, err := s.times.GetTimes(ctx, q)
	if err != nil {
		return nil, fmt.Errorf("there was an error connecting to the times API: %w", err)
	}

	return collectStream(stream)
}

// CreateTimeCtx is CreateTime but honors the caller's context and mutates
// `t` in place with the server-assigned id, created_at, updated_at.
func (s *Session) CreateTimeCtx(ctx context.Context, t *api.Time) error {
	out, err := s.times.CreateTime(ctx, t)
	if err != nil {
		return fmt.Errorf("failed to create time: %w", err)
	}

	proto.Reset(t)
	proto.Merge(t, out)

	return nil
}

// UpdateTimeCtx is UpdateTime but honors the caller's context and mutates
// `t` in place with the server response (updated_at refresh).
func (s *Session) UpdateTimeCtx(ctx context.Context, t *api.Time) error {
	out, err := s.times.UpdateTime(ctx, t)
	if err != nil {
		return fmt.Errorf("failed to update time: %w", err)
	}

	proto.Reset(t)
	proto.Merge(t, out)

	return nil
}

// DeleteTimeCtx is DeleteTime but honors the caller's context.
func (s *Session) DeleteTimeCtx(ctx context.Context, t *api.Time) error {
	if _, err := s.times.DeleteTime(ctx, t); err != nil {
		return fmt.Errorf("failed to delete time: %w", err)
	}

	return nil
}
