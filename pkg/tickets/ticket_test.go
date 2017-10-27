package tickets_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/composit/slowmo/pkg/auth"
	"github.com/composit/slowmo/pkg/tickets"
)

func TestCreateTicket(t *testing.T) {
	api := SMStub()
	s := auth.NewSession(api.URL, "/dev/null")

	if err := tickets.Create(s, "good ole ticket"); err != nil {
		t.Error(err)
	}
}

func TestCreateBadTicket(t *testing.T) {
	api := SMStub()
	s := auth.NewSession(api.URL, "/dev/null")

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
	api := SMStub()
	s := auth.NewSession(api.URL, "/dev/null")

	if err := tickets.ListTickets(s); err != nil {
		t.Error(err)
	}
}
