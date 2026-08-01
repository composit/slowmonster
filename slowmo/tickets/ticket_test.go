package tickets_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"git.sr.ht/~mr_mattr/slowmonster/api"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/client"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/testhelper"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/tickets"
)

var errBadTicket = errors.New("bad ticket")

func TestCreateTicket(t *testing.T) {
	t.Parallel()

	s := &TestTicketClient{}
	u := testhelper.NewReturner()

	if err := tickets.Create(t.Context(), s, u, "good ole ticket", ""); err != nil {
		t.Error(err)
	}
}

func TestCreateBadTicket(t *testing.T) {
	t.Parallel()

	s := &TestTicketClient{
		Error: errBadTicket,
	}
	u := testhelper.NewReturner()
	u.SetReads("prompted description", "")

	err := tickets.Create(t.Context(), s, u, "", "")
	if err == nil {
		t.Fatal("should have failed to create bad ticket")
	}

	if !strings.Contains(err.Error(), "bad ticket") {
		t.Errorf("bad error message: %s", err)
	}
}

func TestCreatePromptsForDescription(t *testing.T) {
	t.Parallel()

	s := &TestTicketClient{}
	u := testhelper.NewReturner()
	u.SetReads("prompted description", "")

	if err := tickets.Create(t.Context(), s, u, "", ""); err != nil {
		t.Error(err)
	}
}

// make sure the json doesn't include time "zero values"
func TestTicketTimeValuesAreNullInJSON(t *testing.T) {
	t.Parallel()

	tk := tickets.Ticket{}

	tj, err := json.Marshal(tk)
	if err != nil {
		t.Error(err)
	}

	if !strings.Contains(string(tj), `"closed_at":null`) {
		t.Errorf("closed at is not null: %s", tj)
	}
}

func TestListTickets(t *testing.T) {
	t.Parallel()

	closedAt := time.Now().UnixNano()
	p := int64(456)
	s := &TestTicketClient{
		Tickets: []*api.Ticket{{
			Id:          "123",
			Description: "pretty good ticket",
			ClosedAt:    &closedAt,
			Priority:    &p,
		}},
	}
	u := testhelper.NewReturner()

	if err := tickets.ListTickets(t.Context(), s, u); err != nil {
		t.Error(err)
	}
}

// TestTicketClient is a test double for client.TicketClient.
type TestTicketClient struct {
	Error           error
	Tickets         []*api.Ticket
	CreatedTickets  []*api.Ticket
	UpdatedTickets  []*api.Ticket
	ReorderedOrders []client.TicketOrder
	ClearedIDs      []string
}

// GetTickets implements client.TicketClient.
func (c *TestTicketClient) GetTickets(_ context.Context) ([]*api.Ticket, error) {
	return c.Tickets, c.Error
}

// CreateTicket implements client.TicketClient.
func (c *TestTicketClient) CreateTicket(_ context.Context, t *api.Ticket) (*api.Ticket, error) {
	c.CreatedTickets = append(c.CreatedTickets, t)

	return t, c.Error
}

// UpdateTicket implements client.TicketClient.
func (c *TestTicketClient) UpdateTicket(_ context.Context, t *api.Ticket) (*api.Ticket, error) {
	c.UpdatedTickets = append(c.UpdatedTickets, t)

	return t, c.Error
}

// DeleteTicket implements client.TicketClient.
func (c *TestTicketClient) DeleteTicket(_ context.Context, _ *api.Ticket) error {
	return c.Error
}

// ReorderTickets implements client.TicketClient.
func (c *TestTicketClient) ReorderTickets(_ context.Context, orders []client.TicketOrder, clearIDs []string) error {
	c.ReorderedOrders = orders
	c.ClearedIDs = clearIDs

	return c.Error
}
