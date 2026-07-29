package tickets_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"git.sr.ht/~mr_mattr/slowmonster/api"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/testhelper"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/tickets"
)

var errTestError = errors.New("test error")

func TestAddAmount(t *testing.T) {
	t.Parallel()

	s := &testAmountClient{}
	u := testhelper.NewReturner()

	if err := tickets.Add(t.Context(), s, u, "123", 456.7, time.Now().UTC()); err != nil {
		t.Error(err)
	}
}

func TestAddBadAmount(t *testing.T) {
	t.Parallel()

	s := &testAmountClient{
		Error: errTestError,
	}
	u := testhelper.NewReturner()

	// a ticket id that the user does not have access to
	err := tickets.Add(t.Context(), s, u, "456", 456.7, time.Now().UTC())
	if err == nil {
		t.Fatal("should have failed to add to the ticket")
	}

	if !strings.Contains(err.Error(), "test error") {
		t.Errorf("bad error message: %s", err)
	}
}

type testAmountClient struct {
	Error   error
	Amounts []*api.Amount
}

func (c *testAmountClient) GetAmounts(_ context.Context, _ *api.AmountQuery) ([]*api.Amount, error) {
	return c.Amounts, c.Error
}

func (c *testAmountClient) CreateAmount(_ context.Context, _ *api.Amount) error {
	return c.Error
}

func (c *testAmountClient) UpdateAmount(_ context.Context, _ *api.Amount) error {
	return c.Error
}

func (c *testAmountClient) DeleteAmount(_ context.Context, _ *api.Amount) error {
	return c.Error
}
