package reports

import (
	"encoding/json"
	"fmt"
	"io/ioutil"
	"time"

	"github.com/composit/slowmo/pkg/auth"
	"github.com/composit/slowmo/pkg/tickets"
	"github.com/pkg/errors"
)

const reportPath = "reports"

type TicketReport struct {
	TicketID    int     `json:"id"`
	Description int     `json:"description"`
	Total       int     `json:"total"`
	Totals      []Total `json:"totals"`
}

type Total struct {
	StartTime time.Time `json:"start_time"`
	EndTime   time.Time `json:"end_time"`
	Total     int       `json:"total"`
}

func Report(s *auth.Session, ticketIDs []int, startTime time.Time, endTime time.Time) error {
	query := fmt.Sprintf("?ticket_ids=%s", ticketIDs)

	if !startTime.IsZero() {
		query = query + fmt.Sprintf("&start_time=%s", startTime)
	}

	if !endTime.IsZero() {
		query = query + fmt.Sprintf("&end_time=%s", endTime)
	}

	resp, err := s.Do("", "GET", reportPath+query)
	if err != nil {
		return errors.Wrap(err, "failed requesting")
	}

	if resp.StatusCode != 200 {
		return tickets.bodyErrs(resp.Body, "requesting a report")
	}

	defer resp.Body.Close()

	rBody, err := ioutil.ReadAll(resp.Body)
	if err != nil {
		return errors.Wrap(err, "failed to read the response body")
	}

	tickets := struct {
		Tickets []TicketReport `json:"tickets"`
	}{}
	if err := json.Unmarshal(rBody, &tickets); err != nil {
		return errors.Wrap(err, "failed to process the server response")
	}

	for _, t := range tickets.Tickets {
		fmt.Printf("%d - %s", t.ID, t.Description)
	}

	return nil
}
