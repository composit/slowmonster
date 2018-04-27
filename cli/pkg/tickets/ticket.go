package tickets

import (
	"encoding/json"
	"fmt"
	"io/ioutil"
	"time"

	"github.com/composit/slowmo/cli/pkg/auth"
	"github.com/composit/slowmo/cli/pkg/display"
	"github.com/pkg/errors"
)

const ticketPath = "tickets"

//Ticket is an activity that a user can log time or amounts against
type Ticket struct {
	ID          int        `json:"id"`
	Description string     `json:"description"`
	ClosedAt    *time.Time `json:"closed_at"`
	DaysInWeek  float32    `json:"days_in_week"`
	Priority    int        `json:"priority"`
}

//Create adds a new ticket to the user's list of tickets
func Create(s *auth.Session, description string) error {
	body := struct {
		Ticket Ticket `json:"ticket"`
	}{
		Ticket: Ticket{
			Description: description,
		},
	}

	resp, err := s.Do(body, "POST", ticketPath)
	if err != nil {
		return errors.Wrap(err, "failed requesting")
	}

	if resp.StatusCode != 201 {
		return display.BodyErrs(resp.Body, "creating the ticket")
	}

	fmt.Printf("Ticket created: %s\n", description)
	return nil
}

//ListTickets displays the tickets assigned to a user
func ListTickets(s *auth.Session) error {
	resp, err := s.Do(nil, "GET", ticketPath)
	if err != nil {
		return errors.Wrap(err, "failed requesting")
	}

	if resp.StatusCode != 200 {
		return display.BodyErrs(resp.Body, "requesting the tickets")
	}

	defer resp.Body.Close()

	rBody, err := ioutil.ReadAll(resp.Body)
	if err != nil {
		return errors.Wrap(err, "failed to read the response body")
	}

	tickets := struct {
		Tickets []Ticket `json:"data"`
	}{}
	if err := json.Unmarshal(rBody, &tickets); err != nil {
		return errors.Wrap(err, "failed to process the server response")
	}

	for _, t := range tickets.Tickets {
		fmt.Printf("%d - %s\n", t.ID, t.Description)
	}

	return nil
}
