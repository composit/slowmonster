package client

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"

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
	c := api.NewAmountServClient(s.Conn)

	stream, err := c.GetAmounts(context.Background(), q)
	if err != nil {
		return []*api.Amount{}, fmt.Errorf("there was an error connecting to the amounts API: %w", err)
	}

	amounts := []*api.Amount{}

	for {
		a, recvErr := stream.Recv()
		if errors.Is(recvErr, io.EOF) {
			break
		}

		if recvErr != nil {
			return amounts, fmt.Errorf("there was an error receiving amounts from the API: %w", recvErr)
		}

		amounts = append(amounts, a)
	}

	return amounts, nil
}

// CreateAmount calls the API to create an amount.
func (s *Session) CreateAmount(a *api.Amount) error {
	c := api.NewAmountServClient(s.Conn)

	_, err := c.CreateAmount(context.Background(), a)
	if err != nil {
		return fmt.Errorf("failed to create amount: %w", err)
	}

	return nil
}

// UpdateAmount calls the API to update an amount.
func (s *Session) UpdateAmount(a *api.Amount) error {
	c := api.NewAmountServClient(s.Conn)

	newA, err := c.UpdateAmount(context.Background(), a)
	if err != nil {
		return fmt.Errorf("failed to update amount: %w", err)
	}

	slog.DebugContext(context.Background(), "updated amount", "amount", newA)

	return nil
}

// DeleteAmount calls the API to delete an amount.
func (s *Session) DeleteAmount(a *api.Amount) error {
	c := api.NewAmountServClient(s.Conn)

	if _, err := c.DeleteAmount(context.Background(), a); err != nil {
		return fmt.Errorf("failed to delete amount: %w", err)
	}

	return nil
}
