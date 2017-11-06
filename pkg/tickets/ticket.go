package tickets

import (
	"encoding/json"
	"fmt"
	"io/ioutil"
	"time"

	"github.com/composit/slowmo/pkg/auth"
	"github.com/pkg/errors"
)

const ticketPath = "tickets"

type Ticket struct {
	ID          int        `json:"id"`
	Description string     `json:"description"`
	ClosedAt    *time.Time `json:"closed_at"`
	DaysInWeek  float32    `json:"days_in_week"`
	Priority    int        `json:"priority"`
}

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
		return fmt.Errorf("there was an error creating the ticket: %s\n", resp.Status)
	}

	fmt.Printf("Ticket created: %s\n", description)
	return nil
}

func ListTickets(s *auth.Session) error {
	resp, err := s.Do("", "GET", ticketPath)
	if err != nil {
		return errors.Wrap(err, "failed requesting")
	}

	if resp.StatusCode != 200 {
		return fmt.Errorf("there was an error requesting the tickets: %s\n", resp.Status)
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
