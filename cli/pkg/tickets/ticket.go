package tickets

import (
	"time"

	"github.com/composit/slowmo/cli/pkg/client"
	"github.com/composit/slowmo/cli/pkg/ui"
	"github.com/pkg/errors"
)

//Ticket is an activity that a user can log time or amounts against
type Ticket struct {
	ID          int64      `json:"id"`
	Description string     `json:"description"`
	ClosedAt    *time.Time `json:"closed_at"`
	DaysInWeek  float32    `json:"days_in_week"`
	Priority    int64      `json:"priority"`
}

//Create adds a new ticket to the user's list of tickets
func Create(description string) error {
	body := struct {
		Ticket Ticket `json:"ticket"`
	}{
		Ticket: Ticket{
			Description: description,
		},
	}

	if err := client.C.CreateTicket(t); err != nil {
		return errors.Wrap(err, "API error")
	}

	ui.UI.Displayf("Ticket created: %s\n", description)
	return nil
}

//ListTickets displays the tickets assigned to a user
func ListTickets() error {
	tickets, err := client.C.ListTickets()
	if err != nil {
		return errors.Wrap(err, "API error")
	}

	for _, t := range tickets.Tickets {
		ui.UI.Displayf("%d - %s\n", t.ID, t.Description)
	}

	return nil
}
