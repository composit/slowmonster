package tickets_test

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/composit/slowmo/api"
	"github.com/composit/slowmo/cli/pkg/tickets"
)

func TestCreateTicket(t *testing.T) {
	s := &TestTicketClient{}

	if err := tickets.Create(s, "good ole ticket"); err != nil {
		t.Error(err)
	}
}

func TestCreateBadTicket(t *testing.T) {
	s := &TestTicketClient{
		Error: fmt.Errorf("bad ticket"),
	}

	err := tickets.Create(s, "")
	if err == nil {
		t.Error("should have failed to create bad ticket")
	}

	if !strings.Contains(err.Error(), "there was an error creating the ticket") {
		t.Errorf("bad error message: %s", err)
	}
}

// make sure the json doesn't include time "zero values"
func TestTicketTimeValuesAreNullInJSON(t *testing.T) {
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
	s := &TestTicketClient{
		Tickets: []api.Ticket{{
			Id:          123,
			Description: "pretty good ticket",
			ClosedAt:    time.Now().UnixNano(),
			Priority:    456,
		}},
	}

	if err := tickets.ListTickets(s); err != nil {
		t.Error(err)
	}
}

type TestTicketClient struct {
	Tickets []api.Ticket
	Error   error
}

func (c *TestTicketClient) GetTickets() ([]api.Ticket, error) {
	return c.Tickets, c.Error
}

func (c *TestTicketClient) CreateTicket(t api.Ticket) error {
	return c.Error
}

func (c *TestTicketClient) UpdateTicket(t api.Ticket) error {
	return c.Error
}

func (c *TestTicketClient) DeleteTicket(t api.Ticket) error {
	return c.Error
}
