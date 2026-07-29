package client //nolint:dupl // amounts and times are parallel per-resource client wrappers; sharing would obscure each API

import (
	"context"
	"fmt"

	"google.golang.org/protobuf/proto"

	"git.sr.ht/~mr_mattr/slowmonster/api"
)

// AmountClient is the interface to the amounts API
type AmountClient interface {
	GetAmounts(ctx context.Context, query *api.AmountQuery) ([]*api.Amount, error)
	CreateAmount(ctx context.Context, amount *api.Amount) error
	UpdateAmount(ctx context.Context, amount *api.Amount) error
	DeleteAmount(ctx context.Context, amount *api.Amount) error
}

// GetAmounts calls the API to get amounts according to query params.
func (s *Session) GetAmounts(ctx context.Context, q *api.AmountQuery) ([]*api.Amount, error) {
	stream, err := s.amounts.GetAmounts(ctx, q)
	if err != nil {
		return nil, fmt.Errorf("there was an error connecting to the amounts API: %w", err)
	}

	return collectStream(stream)
}

// GetAmountsCtx is a deprecated alias for GetAmounts.
//
// Deprecated: use GetAmounts.
func (s *Session) GetAmountsCtx(ctx context.Context, q *api.AmountQuery) ([]*api.Amount, error) {
	return s.GetAmounts(ctx, q)
}

// CreateAmount calls the API to create an amount and mutates `a` in place
// with the server response.
func (s *Session) CreateAmount(ctx context.Context, a *api.Amount) error {
	out, err := s.amounts.CreateAmount(ctx, a)
	if err != nil {
		return fmt.Errorf("failed to create amount: %w", err)
	}

	proto.Reset(a)
	proto.Merge(a, out)

	return nil
}

// CreateAmountCtx is a deprecated alias for CreateAmount.
//
// Deprecated: use CreateAmount.
func (s *Session) CreateAmountCtx(ctx context.Context, a *api.Amount) error {
	return s.CreateAmount(ctx, a)
}

// UpdateAmount calls the API to update an amount and mutates `a` in place
// with the server response.
func (s *Session) UpdateAmount(ctx context.Context, a *api.Amount) error {
	out, err := s.amounts.UpdateAmount(ctx, a)
	if err != nil {
		return fmt.Errorf("failed to update amount: %w", err)
	}

	proto.Reset(a)
	proto.Merge(a, out)

	return nil
}

// UpdateAmountCtx is a deprecated alias for UpdateAmount.
//
// Deprecated: use UpdateAmount.
func (s *Session) UpdateAmountCtx(ctx context.Context, a *api.Amount) error {
	return s.UpdateAmount(ctx, a)
}

// DeleteAmount calls the API to delete an amount.
func (s *Session) DeleteAmount(ctx context.Context, a *api.Amount) error {
	if _, err := s.amounts.DeleteAmount(ctx, a); err != nil {
		return fmt.Errorf("failed to delete amount: %w", err)
	}

	return nil
}

// DeleteAmountCtx is a deprecated alias for DeleteAmount.
//
// Deprecated: use DeleteAmount.
func (s *Session) DeleteAmountCtx(ctx context.Context, a *api.Amount) error {
	return s.DeleteAmount(ctx, a)
}
