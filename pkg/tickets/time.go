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

const timePath = "times"

type Time struct {
	TicketID  int       `json:"ticket_id"`
	StartedAt time.Time `json:"started_at"`
	BrokeAt   time.Time `json:"broke_at"`
	EndedAt   time.Time `json:"ended_at"`
}

func Start(s *auth.Session, ticketID int, t time.Time) error {
	body := struct {
		Time Time `json:"time"`
	}{
		Time: Time{
			TicketID:  ticketID,
			StartedAt: t,
		},
	}

	b, err := json.Marshal(body)
	if err != nil {
		return errors.Wrap(err, "failed to build the request body")
	}

	req, err := http.NewRequest("POST", s.URL(timePath), bytes.NewBuffer(b))
	if err != nil {
		return errors.Wrap(err, "failed building request")
	}

	resp, err := s.Do(req)
	if err != nil {
		return errors.Wrap(err, "failed requesting")
	}

	if resp.StatusCode != 201 {
		return fmt.Errorf("there was an error starting the ticket: %s\n", resp.Status)
	}

	fmt.Printf("Ticket started at %s\n", t)

	return nil
}
