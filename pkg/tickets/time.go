package tickets

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io/ioutil"
	"net/http"
	"strconv"
	"time"

	"github.com/composit/slowmo/pkg/auth"
	"github.com/pkg/errors"
)

const timePath = "times"

type Time struct {
	ID          int        `json:"id,omitempty"`
	TicketID    int        `json:"ticket_id,omitempty"`
	Description string     `json:"ticket_description,omitempty"`
	StartedAt   *time.Time `json:"started_at,omitempty"`
	BrokeAt     *time.Time `json:"broke_at,omitempty"`
	EndedAt     *time.Time `json:"ended_at,omitempty"`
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
		return fmt.Errorf("there was an error starting the ticket: %s", resp.Status)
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

func ListTimes(s *auth.Session) error {
	req, err := http.NewRequest("GET", s.URL(timePath), nil)
	if err != nil {
		return errors.Wrap(err, "failed building request")
	}

	resp, err := s.Do(req)
	if err != nil {
		return errors.Wrap(err, "failed requesting")
	}

	if resp.StatusCode != 200 {
		return fmt.Errorf("there was an error requesting the times: %s\n", resp.Status)
	}

	defer resp.Body.Close()

	rBody, err := ioutil.ReadAll(resp.Body)
	if err != nil {
		return errors.Wrap(err, "failed to read the response body")
	}

	times := struct {
		Times []Time `json:"data"`
	}{}
	if err := json.Unmarshal(rBody, &times); err != nil {
		return errors.Wrap(err, "failed to process the server response")
	}

	for _, t := range times.Times {
		fmt.Printf("%d - %d - %s\n", t.ID, t.TicketID, t.Description)
		if t.StartedAt != nil {
			fmt.Printf("Started: %s\n", t.StartedAt)
		}
		if t.BrokeAt != nil {
			fmt.Printf("Broke: %s\n", t.BrokeAt)
		}
		if t.EndedAt != nil {
			fmt.Printf("Ended: %s\n", t.EndedAt)
		}
	}

	return nil
}
