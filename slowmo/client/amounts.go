package client //nolint:dupl // amounts and times are parallel per-resource client wrappers; sharing would obscure each API

import (
	"context"
	"fmt"
	"log/slog"

	"google.golang.org/protobuf/proto"

	"git.sr.ht/~mr_mattr/slowmonster/api"
)

// AmountClient is the interface to the amounts API
type AmountClient interface {
	GetAmounts(query *api.AmountQuery) ([]*api.Amount, error)
	CreateAmount(amount *api.Amount) error
	UpdateAmount(amount *api.Amount) error
	DeleteAmount(amount *api.Amount) error
}

// GetAmounts calls the API to get amounts according to query params.
func (s *Session) GetAmounts(q *api.AmountQuery) ([]*api.Amount, error) {
	stream, err := s.amounts.GetAmounts(context.Background(), q)
	if err != nil {
		return nil, fmt.Errorf("there was an error connecting to the amounts API: %w", err)
	}

	return collectStream(stream)
}

// CreateAmount calls the API to create an amount.
func (s *Session) CreateAmount(a *api.Amount) error {
	_, err := s.amounts.CreateAmount(context.Background(), a)
	if err != nil {
		return fmt.Errorf("failed to create amount: %w", err)
	}

	return nil
}

// UpdateAmount calls the API to update an amount.
func (s *Session) UpdateAmount(a *api.Amount) error {
	newA, err := s.amounts.UpdateAmount(context.Background(), a)
	if err != nil {
		return fmt.Errorf("failed to update amount: %w", err)
	}

	slog.DebugContext(context.Background(), "updated amount", "amount", newA)

	return nil
}

// DeleteAmount calls the API to delete an amount.
func (s *Session) DeleteAmount(a *api.Amount) error {
	if _, err := s.amounts.DeleteAmount(context.Background(), a); err != nil {
		return fmt.Errorf("failed to delete amount: %w", err)
	}

	return nil
}

// GetAmountsCtx is GetAmounts but honors the caller's context.
func (s *Session) GetAmountsCtx(ctx context.Context, q *api.AmountQuery) ([]*api.Amount, error) {
	stream, err := s.amounts.GetAmounts(ctx, q)
	if err != nil {
		return nil, fmt.Errorf("there was an error connecting to the amounts API: %w", err)
	}

	return collectStream(stream)
}

// CreateAmountCtx is CreateAmount but honors the caller's context and
// mutates `a` in place with the server response.
func (s *Session) CreateAmountCtx(ctx context.Context, a *api.Amount) error {
	out, err := s.amounts.CreateAmount(ctx, a)
	if err != nil {
		return fmt.Errorf("failed to create amount: %w", err)
	}

	proto.Reset(a)
	proto.Merge(a, out)

	return nil
}

// UpdateAmountCtx is UpdateAmount but honors the caller's context and
// mutates `a` in place with the server response.
func (s *Session) UpdateAmountCtx(ctx context.Context, a *api.Amount) error {
	out, err := s.amounts.UpdateAmount(ctx, a)
	if err != nil {
		return fmt.Errorf("failed to update amount: %w", err)
	}

	proto.Reset(a)
	proto.Merge(a, out)

	return nil
}

// DeleteAmountCtx is DeleteAmount but honors the caller's context.
func (s *Session) DeleteAmountCtx(ctx context.Context, a *api.Amount) error {
	if _, err := s.amounts.DeleteAmount(ctx, a); err != nil {
		return fmt.Errorf("failed to delete amount: %w", err)
	}

	return nil
}
