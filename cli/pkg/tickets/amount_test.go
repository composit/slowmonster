package tickets_test

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/composit/slowmo/api"
	"github.com/composit/slowmo/cli/pkg/tickets"
	"github.com/composit/slowmo/cli/testhelper"
)

var amountHandler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
	if r.Method == "POST" && r.RequestURI == "/api/amounts" {
		a := struct {
			Amount tickets.Amount `json:"amount"`
		}{}

		if err := testhelper.UnmarshalBody(r.Body, &a); err != nil {
			panic(err)
		}

		if a.Amount.TicketID == 123 {
			w.WriteHeader(201)
			return
		}
	}

	w.WriteHeader(400)
})

func TestAddAmount(t *testing.T) {
	s := testhelper.NewTestSession(amountHandler)

	if err := tickets.Add(s, 123, 456.7, time.Now().UTC()); err != nil {
		t.Error(err)
	}
}

func TestAddBadAmount(t *testing.T) {
	s := testhelper.NewTestSession(amountHandler)

	// a ticket id that the user does not have access to
	err := tickets.Add(s, 456, 456.7, time.Now().UTC())
	if err == nil {
		t.Error("should have failed to add to the ticket")
	}

	if !strings.Contains(err.Error(), "there was an error adding to the ticket") {
		t.Errorf("bad error message: %s", err)
	}
}

type testAmountClient struct {
	Amounts []api.Amount
	Error   error
}

func (c *testAmountClient) GetAmounts(q api.AmountsQuery) ([]api.Amount, error) {
	return c.Amounts, c.Error
}

func (c *testAmountClient) CreateAmount(a api.Amount) error {
	return c.Error
}

func (c *testAmountClient) UpdateAmount(a api.Amount) error {
	return c.Error
}

func (c *testAmountClient) DeleteAmount(a api.Amount) error {
	return c.Error
}
