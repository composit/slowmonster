package tickets

import (
	"context"
	"fmt"

	"git.sr.ht/~mr_mattr/slowmonster/slowmo/client"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/ui"
)

// EditNotes opens a ticket's notes in the user's editor and saves any changes.
func EditNotes(ctx context.Context, c client.TicketClient, u ui.Interactor, ticketID string) error {
	ticket, err := findTicket(ctx, c, ticketID)
	if err != nil {
		return err
	}

	edited, err := u.Edit([]byte(ticket.GetNotes()), ".md")
	if err != nil {
		return fmt.Errorf("editing notes: %w", err)
	}

	newNotes := string(edited)
	if newNotes == ticket.GetNotes() {
		u.Displayln("No changes made.")

		return nil
	}

	ticket.Notes = newNotes

	if _, err := c.UpdateTicket(ctx, ticket); err != nil {
		return fmt.Errorf("updating notes: %w", err)
	}

	u.Displayf("Notes updated for ticket %s.\n", ticketID)

	return nil
}
