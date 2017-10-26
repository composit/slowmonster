package tickets

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/composit/slowmo/pkg/auth"
	"github.com/pkg/errors"
)

const ticketPath = "tickets"

type Ticket struct {
	Description string     `json:"description"`
	ClosedAt    *time.Time `json:"closed_at"`
	DaysInWeek  int        `json:"days_in_week"`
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

	b, err := json.Marshal(body)
	if err != nil {
		return errors.Wrap(err, "failed to build the request body")
	}

	req, err := http.NewRequest("POST", s.URL(ticketPath), bytes.NewBuffer(b))
	if err != nil {
		return errors.Wrap(err, "failed building request")
	}

	resp, err := s.Do(req)
	if err != nil {
		return errors.Wrap(err, "failed requesting")
	}

	if resp.StatusCode != 201 {
		return fmt.Errorf("there was an error creating the ticket: %s\n", resp.Status)
	}

	fmt.Printf("Ticket created: %s\n", description)
	return nil
}
