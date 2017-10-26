package tickets

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/composit/slowmo/pkg/auth"
	"github.com/pkg/errors"
)

const timePath = "times"

type Time struct {
	ID        int        `json:"id"`
	TicketID  int        `json:"ticket_id"`
	StartedAt *time.Time `json:"started_at"`
	BrokeAt   *time.Time `json:"broke_at"`
	EndedAt   *time.Time `json:"ended_at"`
}

func Start(s *auth.Session, ticketID int, t time.Time) error {
	body := struct {
		Time Time `json:"time"`
	}{
		Time: Time{
			TicketID:  ticketID,
			StartedAt: &t,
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

func Stop(s *auth.Session, timeID int, t time.Time) error {
	tm := Time{
		ID:      timeID,
		EndedAt: &t,
	}

	if err := update(s, tm); err != nil {
		return errors.Wrap(err, "failed updating time")
	}

	fmt.Printf("Time stopped at %s\n", t)

	return nil
}

func Break(s *auth.Session, timeID int, t time.Time) error {
	tm := Time{
		ID:      timeID,
		BrokeAt: &t,
	}

	if err := update(s, tm); err != nil {
		return errors.Wrap(err, "failed updating time")
	}

	fmt.Printf("Time broke at %s\n", t)

	return nil
}

func update(s *auth.Session, t Time) error {
	body := struct {
		Time Time `json:"time"`
	}{
		Time: t,
	}

	b, err := json.Marshal(body)
	if err != nil {
		return errors.Wrap(err, "failed to build the request body")
	}

	req, err := http.NewRequest("PATCH", s.URL(timePath, strconv.Itoa(t.ID)), bytes.NewBuffer(b))
	if err != nil {
		return errors.Wrap(err, "failed building request")
	}

	resp, err := s.Do(req)
	if err != nil {
		return errors.Wrap(err, "failed requesting")
	}

	if resp.StatusCode != 200 {
		return fmt.Errorf("there was an error updating the time: %s\n", resp.Status)
	}

	return nil
}
