package cmd

import (
	"errors"
	"fmt"
	"time"

	"github.com/spf13/cobra"

	"git.sr.ht/~mr_mattr/slowmonster/slowmo/picker"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/tickets"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/ui"
)

func newStartCmd() *cobra.Command {
	var ticketID int64

	cmd := &cobra.Command{
		Use:   "start",
		Short: "start a ticket",
		Long:  `Start a ticket`,
		RunE: func(cmd *cobra.Command, _ []string) error {
			app := appFromCmd(cmd)

			if ticketID == 0 {
				selected, err := pickTicket(app)
				if err != nil {
					if errors.Is(err, ui.ErrSelectionCanceled) {
						return nil
					}

					return err
				}

				ticketID = selected
			}

			startTime := time.Now().UTC()

			return tickets.Start(app.Client, app.UI, ticketID, &startTime)
		},
	}

	cmd.Flags().Int64Var(&ticketID, "ticket-id", 0, "the ID of the ticket to start")

	return cmd
}

func pickTicket(app *App) (int64, error) {
	apiTickets, err := app.Client.GetTickets()
	if err != nil {
		return 0, fmt.Errorf("failed to fetch tickets: %w", err)
	}

	items := make([]picker.Item, len(apiTickets))
	for i := range apiTickets {
		items[i] = picker.Item{
			ID:    apiTickets[i].GetId(),
			Label: fmt.Sprintf("%d - %s", apiTickets[i].GetId(), apiTickets[i].GetDescription()),
		}
	}

	id, err := picker.Pick(app.UI, items, "open tickets")
	if err != nil {
		return 0, fmt.Errorf("ticket selection failed: %w", err)
	}

	return id, nil
}
