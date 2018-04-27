package tickets_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/composit/slowmo/cli/pkg/tickets"
	"github.com/composit/slowmo/cli/testhelper"
)

var ticketHandler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
	if r.RequestURI == "/api/tickets" {
		switch r.Method {
		case "GET":
			w.Write([]byte(`{"data":
						[{"id":123,
						"description":"pretty good ticket",
						"closed_at":"2017-01-01T00:01:02.000000Z",
						"priority":456}]}`))
			return
		case "POST":
			t := struct {
				Ticket tickets.Ticket `json:"ticket"`
			}{}

			if err := testhelper.UnmarshalBody(r.Body, &t); err != nil {
				panic(err)
			}

			if t.Ticket.Description == "" {
				w.WriteHeader(400)
				return
			}

			w.WriteHeader(201)
			return
		}
	}

	w.WriteHeader(400)
})

func TestCreateTicket(t *testing.T) {
	s := testhelper.NewTestSession(ticketHandler)

	if err := tickets.Create(s, "good ole ticket"); err != nil {
		t.Error(err)
	}
}

func TestCreateBadTicket(t *testing.T) {
	s := testhelper.NewTestSession(ticketHandler)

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
	s := testhelper.NewTestSession(ticketHandler)

	if err := tickets.ListTickets(s); err != nil {
		t.Error(err)
	}
}
