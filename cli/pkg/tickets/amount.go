package tickets

import (
	"fmt"
	"strconv"
	"time"

	"github.com/composit/slowmo/cli/pkg/auth"
	"github.com/composit/slowmo/cli/pkg/display"
	"github.com/pkg/errors"
)

const amountPath = "amounts"

type amountBody struct {
	Amount Amount `json:"amount"`
}

//Amount is numerical value tied to a ticket at a specific time
type Amount struct {
	ID          int       `json:"id,omitempty"`
	TicketID    int       `json:"ticket_id"`
	Description string    `json:"ticket_description,omitempty"`
	Amount      float64   `json:"amount"`
	AmountedAt  time.Time `json:"amounted_at"`
}

//Add adds a new amount to a ticket
func Add(s *auth.Session, ticketID int, a float64, amountedAt time.Time) error {
	am := Amount{
		TicketID:   ticketID,
		Amount:     a,
		AmountedAt: amountedAt,
	}

	if err := createAmount(s, am); err != nil {
		return errors.Wrap(err, "failed creating amount")
	}

	fmt.Printf("%f added to ticket\n", a)

	return nil
}

func createAmount(s *auth.Session, a Amount) error {
	body := amountBody{Amount: a}

	resp, err := s.Do(body, "POST", amountPath)
	if err != nil {
		return errors.Wrap(err, "failed requesting")
	}

	if resp.StatusCode != 201 {
		return display.BodyErrs(resp.Body, "adding to the ticket")
	}

	return nil
}

func updateAmount(s *auth.Session, a Amount) error {
	body := amountBody{Amount: a}

	resp, err := s.Do(body, "PATCH", amountPath, strconv.Itoa(a.ID))
	if err != nil {
		return errors.Wrap(err, "failed requesting")
	}

	if resp.StatusCode != 200 {
		return display.BodyErrs(resp.Body, "updating the amount")
	}

	return nil
}

func deleteAmount(s *auth.Session, a Amount) error {
	resp, err := s.Do(nil, "DELETE", amountPath, strconv.Itoa(a.ID))
	if err != nil {
		return errors.Wrap(err, "failed requesting")
	}

	if resp.StatusCode != 204 {
		return display.BodyErrs(resp.Body, "deleting the amount")
	}

	return nil
}
