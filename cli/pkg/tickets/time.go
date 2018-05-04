package tickets

import (
	"encoding/json"
	"io/ioutil"
	"strconv"
	"time"

	"github.com/composit/slowmo/cli/pkg/app"
	"github.com/composit/slowmo/cli/pkg/display"
	"github.com/pkg/errors"
)

const timePath = "times"

type timeBody struct {
	Time Time `json:"time"`
}

//Time is a block of time assigned to a ticket
type Time struct {
	ID          int        `json:"id,omitempty"`
	TicketID    int        `json:"ticket_id,omitempty"`
	Description string     `json:"ticket_description,omitempty"`
	StartedAt   *time.Time `json:"started_at,omitempty"`
	BrokeAt     *time.Time `json:"broke_at,omitempty"`
	EndedAt     *time.Time `json:"ended_at,omitempty"`
}

//Start creates a new time with a StartedAt value of the current time
func Start(s *app.Session, ticketID int, t *time.Time) error {
	tm := Time{
		TicketID:  ticketID,
		StartedAt: t,
	}

	if err := createTime(s, tm); err != nil {
		return errors.Wrap(err, "failed creating time")
	}

	s.Displayf("Ticket started at %s\n", display.TimeStr(t, s.Location()))

	return nil
}

//Stop sets a time's EndedAt value to the current time
func Stop(s *app.Session, timeID int, t *time.Time) error {
	tm := Time{
		ID:      timeID,
		EndedAt: t,
	}

	if err := updateTime(s, tm); err != nil {
		return errors.Wrap(err, "failed updating time")
	}

	s.Displayf("Time stopped at %s\n", display.TimeStr(t, s.Location()))

	return nil
}

//Break sets a time's BrokeAt value to the current time
func Break(s *app.Session, timeID int, t *time.Time) error {
	tm := Time{
		ID:      timeID,
		BrokeAt: t,
	}

	if err := updateTime(s, tm); err != nil {
		return errors.Wrap(err, "failed updating time")
	}

	s.Displayf("Time broke at %s\n", display.TimeStr(t, s.Location()))

	return nil
}

func createTime(s *app.Session, t Time) error {
	body := timeBody{Time: t}

	resp, err := s.Do(body, "POST", timePath)
	if err != nil {
		return errors.Wrap(err, "failed requesting")
	}

	if resp.StatusCode != 201 {
		return display.BodyErrs(resp.Body, "starting the ticket")
	}

	return nil
}

func updateTime(s *app.Session, t Time) error {
	body := timeBody{Time: t}

	resp, err := s.Do(body, "PATCH", timePath, strconv.Itoa(t.ID))
	if err != nil {
		return errors.Wrap(err, "failed requesting")
	}

	if resp.StatusCode != 200 {
		return display.BodyErrs(resp.Body, "updating the time")
	}

	return nil
}

func deleteTime(s *app.Session, t Time) error {
	resp, err := s.Do(nil, "DELETE", timePath, strconv.Itoa(t.ID))
	if err != nil {
		return errors.Wrap(err, "failed requesting")
	}

	if resp.StatusCode != 204 {
		return display.BodyErrs(resp.Body, "deleting the time")
	}

	return nil
}

//ListTimes lists the open times (without end time) associated with a user
func ListTimes(s *app.Session) error {
	resp, err := s.Do(nil, "GET", timePath)
	if err != nil {
		return errors.Wrap(err, "failed requesting")
	}

	if resp.StatusCode != 200 {
		return display.BodyErrs(resp.Body, "requesting the times")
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
		s.Displayf("%d - %d - %s\n", t.ID, t.TicketID, t.Description)
		if t.StartedAt != nil {
			s.Displayf("Started: %s\n", display.TimeStr(t.StartedAt, s.Location()))
		}
		if t.BrokeAt != nil {
			s.Displayf("Broke: %s\n", display.TimeStr(t.BrokeAt, s.Location()))
		}
		if t.EndedAt != nil {
			s.Displayf("Ended: %s\n", display.TimeStr(t.EndedAt, s.Location()))
		}
	}

	return nil
}
