package tickets

import (
	"time"

	"github.com/composit/slowmo/cli/pkg/client"
	"github.com/composit/slowmo/cli/pkg/display"
	"github.com/composit/slowmo/cli/pkg/ui"
	"github.com/pkg/errors"
)

//Time is a block of time assigned to a ticket
type Time struct {
	ID          int64      `json:"id,omitempty"`
	TicketID    int64      `json:"ticket_id,omitempty"`
	Description string     `json:"ticket_description,omitempty"`
	StartedAt   *time.Time `json:"started_at,omitempty"`
	BrokeAt     *time.Time `json:"broke_at,omitempty"`
	EndedAt     *time.Time `json:"ended_at,omitempty"`
}

//Start creates a new time with a StartedAt value of the current time
func Start(ticketID int64, t *time.Time) error {
	tm := Time{
		TicketID:  ticketID,
		StartedAt: t,
	}

	if err := client.C.CreateTime(tm); err != nil {
		return errors.Wrap(err, "API error")
	}

	ui.UI.Displayf("Ticket started at %s\n", display.TimeStr(t, ui.UI.Location()))

	return nil
}

//Stop sets a time's EndedAt value to the current time
func Stop(timeID int64, t *time.Time) error {
	tm := Time{
		ID:      timeID,
		EndedAt: t,
	}

	if err := client.C.UpdateTime(tm); err != nil {
		return errors.Wrap(err, "failed updating time")
	}

	ui.UI.Displayf("Time stopped at %s\n", display.TimeStr(t, ui.UI.Location()))

	return nil
}

//Break sets a time's BrokeAt value to the current time
func Break(timeID int64, t *time.Time) error {
	tm := Time{
		ID:      timeID,
		BrokeAt: t,
	}

	if err := client.C.UpdateTime(tm); err != nil {
		return errors.Wrap(err, "API error")
	}

	ui.UI.Displayf("Time broke at %s\n", display.TimeStr(t, ui.UI.Location()))

	return nil
}

//ListTimes lists the open times (without end time) associated with a user
func ListTimes() error {
	times, err := client.C.ListTimes()
	if err != nil {
		return errors.Wrap(err, "API error")
	}

	for _, t := range times {
		ui.UI.Displayf("%d - %d - %s\n", t.ID, t.TicketID, t.Description)
		if t.StartedAt != nil {
			ui.UI.Displayf("Started: %s\n", display.TimeStr(t.StartedAt, ui.UI.Location()))
		}
		if t.BrokeAt != nil {
			ui.UI.Displayf("Broke: %s\n", display.TimeStr(t.BrokeAt, ui.UI.Location()))
		}
		if t.EndedAt != nil {
			ui.UI.Displayf("Ended: %s\n", display.TimeStr(t.EndedAt, ui.UI.Location()))
		}
	}

	return nil
}
