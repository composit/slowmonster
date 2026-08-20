package cmd

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/spf13/cobra"

	"git.sr.ht/~mr_mattr/slowmonster/slowmo/client"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/picker"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/tickets"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/ui"
)

func newStartCmd() *cobra.Command {
	var ticketID string

	cmd := &cobra.Command{
		Use:   "start",
		Short: "start a ticket",
		Long:  `Start a ticket`,
		RunE: func(cmd *cobra.Command, _ []string) error {
			app := appFromCmd(cmd)

			if ticketID == "" {
				selected, err := pickTicket(cmd.Context(), app.Client, app.UI)
				if err != nil {
					if errors.Is(err, ui.ErrSelectionCanceled) {
						return nil
					}

					return err
				}

				ticketID = selected
			}

			startTime := time.Now().UTC()

			return tickets.Start(cmd.Context(), app.Client, app.UI, ticketID, &startTime)
		},
	}

	cmd.Flags().StringVar(&ticketID, "ticket-id", "", "the ID of the ticket to start")

	return cmd
}

func pickTicket(ctx context.Context, tc client.TicketClient, u ui.Interactor) (string, error) {
	apiTickets, err := tc.GetTickets(ctx)
	if err != nil {
		return "", fmt.Errorf("failed to fetch tickets: %w", err)
	}

	openTickets := tickets.FilterOpen(apiTickets)

	items := make([]picker.Item, len(openTickets))
	for i := range openTickets {
		items[i] = picker.Item{
			ID:    openTickets[i].GetId(),
			Label: fmt.Sprintf("%s - %s", openTickets[i].GetId(), openTickets[i].GetDescription()),
		}
	}

	id, err := picker.Pick(u, items, "open tickets")
	if err != nil {
		return "", fmt.Errorf("ticket selection failed: %w", err)
	}

	return id, nil
}
