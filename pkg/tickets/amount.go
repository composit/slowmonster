package tickets

import (
	"fmt"
	"time"

	"github.com/composit/slowmo/pkg/auth"
	"github.com/composit/slowmo/pkg/display"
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

	resp, err := s.Do(body, "POST", amountPath)
	if err != nil {
		return errors.Wrap(err, "failed requesting")
	}

	if resp.StatusCode != 201 {
		return display.BodyErrs(resp.Body, "adding to the ticket")
	}

	fmt.Printf("%f added to ticket\n", a)

	return nil
}
