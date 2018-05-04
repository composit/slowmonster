package reports

import (
	"encoding/json"
	"fmt"
	"io/ioutil"
	"strconv"
	"strings"
	"time"

	"github.com/composit/slowmo/cli/pkg/app"
	"github.com/composit/slowmo/cli/pkg/display"
	"github.com/pkg/errors"
)

const reportPath = "reports"

//TicketReport represents represents ticket data given some parameters
type TicketReport struct {
	TicketID    int     `json:"id"`
	Description string  `json:"description"`
	Total       float64 `json:"total"`
	Totals      []Total `json:"totals"`
}

//Total is the total time/amount between two times
type Total struct {
	StartTime time.Time `json:"start_time"`
	EndTime   time.Time `json:"end_time"`
	Total     float64   `json:"total"`
}

//TicketTotals retrieves and displays the report information
func TicketTotals(s *app.Session, ticketIDs []int, startTime time.Time, endTime time.Time, reportType string) error {
	query := fmt.Sprintf("?ticket_ids=%s&type=%s", idStr(ticketIDs), reportType)

	if !startTime.IsZero() {
		query = query + fmt.Sprintf("&start_time=%s", startTime.Format(time.RFC3339Nano))
	}

	if !endTime.IsZero() {
		query = query + fmt.Sprintf("&end_time=%s", endTime.Format(time.RFC3339Nano))
	}

	resp, err := s.Do(nil, "GET", reportPath+query)
	if err != nil {
		return errors.Wrap(err, "failed requesting")
	}

	if resp.StatusCode != 200 {
		return display.BodyErrs(resp.Body, "requesting a report")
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
		s.Displayf("%d - %s\n", t.TicketID, t.Description)

		if t.Total != 0.0 {
			s.Displayf("Total: %f\n", t.Total)
		}

		for _, total := range t.Totals {
			s.Displayf("%s - %s: %f\n", display.TimeStr(&total.StartTime, s.Location()), display.TimeStr(&total.EndTime, s.Location()), total.Total)
		}

		s.Displayln("#################")
	}

	return nil
}

func idStr(ids []int) string {
	strs := make([]string, 0, len(ids))
	for _, id := range ids {
		strs = append(strs, strconv.Itoa(id))
	}

	return strings.Join(strs, ",")
}
