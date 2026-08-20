package tickets

import (
	"context"
	"fmt"
	"time"

	"git.sr.ht/~mr_mattr/slowmonster/slowmo/client"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/display"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/ui"
)

// ListClosedTickets lists tickets closed within [since, until), newest first.
// A nil bound leaves that side of the range open. The server does the ordering,
// so the results are displayed in the order they arrive.
func ListClosedTickets(ctx context.Context, c client.ClosedTicketClient, u ui.Interactor, since, until *time.Time) error {
	r, err := c.GetClosedTickets(ctx, since, until)
	if err != nil {
		return fmt.Errorf("API error: %w", err)
	}

	if len(r) == 0 {
		u.Displayln("No tickets closed in that range.")

		return nil
	}

	for _, a := range r {
		t := AToTicket(a)
		renderClosedTicket(u, &t)
	}

	return nil
}

func renderClosedTicket(u ui.Interactor, t *Ticket) {
	if t.ParentID != nil {
		u.Displayf("%s - %s [child of %s]\n", t.ID, t.Description, *t.ParentID)
	} else {
		u.Displayf("%s - %s\n", t.ID, t.Description)
	}

	// Every ticket here came back from a closed_at query, so ClosedAt is set;
	// the nil check only guards against a malformed response.
	if t.ClosedAt != nil {
		u.Displayf("Closed: %s\n", display.DateTimeStr(t.ClosedAt, u.Location()))
	}

	u.Displayln()
}
