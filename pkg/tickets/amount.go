package tickets

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io/ioutil"
	"net/http"
	"time"

	"github.com/composit/slowmo/pkg/auth"
	"github.com/pkg/errors"
)

const amountPath = "amounts"

type Amount struct {
	ID         int       `json:"id,omitempty"`
	TicketID   int       `json:"ticket_id"`
	Amount     float64   `json:"amount"`
	AmountedAt time.Time `json:"amounted_at"`
}

func Add(s *auth.Session, ticketID int, a float64, amountedAt time.Time) error {
	body := struct {
		Amount Amount `json:"amount"`
	}{
		Amount: Amount{
			TicketID:   ticketID,
			Amount:     a,
			AmountedAt: amountedAt,
		},
	}

	b, err := json.Marshal(body)
	if err != nil {
		return errors.Wrap(err, "failed to build the request body")
	}

	req, err := http.NewRequest("POST", s.URL(amountPath), bytes.NewBuffer(b))
	if err != nil {
		return errors.Wrap(err, "failed building request")
	}

	resp, err := s.Do(req)
	if err != nil {
		return errors.Wrap(err, "failed requesting")
	}

	if resp.StatusCode != 201 {
		defer resp.Body.Close()

		rBody, err := ioutil.ReadAll(resp.Body)
		if err != nil {
			return errors.Wrap(err, "failed to read the response body")
		}

		return fmt.Errorf("there was an error adding to the ticket: %s", string(rBody))
	}

	fmt.Printf("%f added to ticket\n", a)

	return nil
}
