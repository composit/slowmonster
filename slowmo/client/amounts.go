package client

import (
	"context"
	"fmt"

	"git.sr.ht/~mr_mattr/slowmonster/api"
)

// AmountClient is the interface to the amounts API
type AmountClient interface {
	GetAmounts(query *api.AmountQuery) ([]*api.Amount, error)
	CreateAmount(amount *api.Amount) error
	UpdateAmount(amount *api.Amount) error
	DeleteAmount(amount *api.Amount) error
}

// GetAmounts calls the API to get amounts according
// to query params
//
//nolint:godox // known improvement
func (s *Session) GetAmounts(_ *api.AmountQuery) ([]*api.Amount, error) {
	// TODO: implement this method
	return []*api.Amount{}, nil
}

// CreateAmount calls the API to create an amount
func (s *Session) CreateAmount(a *api.Amount) error {
	c := api.NewAmountServClient(s.Conn)

	_, err := c.CreateAmount(context.Background(), a)
	if err != nil {
		return fmt.Errorf("failed to create amount: %w", err)
	}

	return nil
}

// UpdateAmount calls the API to update an amount
//
//nolint:godox // known improvement
func (s *Session) UpdateAmount(_ *api.Amount) error {
	// TODO: implement this method
	return nil
}

// DeleteAmount calls the API to delete an amount
//
//nolint:godox // known improvement
func (s *Session) DeleteAmount(_ *api.Amount) error {
	// TODO: implement this method
	return nil
}
