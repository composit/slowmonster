package cmd

import (
	"errors"

	"github.com/spf13/cobra"

	"git.sr.ht/~mr_mattr/slowmonster/slowmo/tickets"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/ui"
)

func newEditCmd() *cobra.Command {
	var ticketID string

	cmd := &cobra.Command{
		Use:   "edit",
		Short: "Edit a ticket",
		Long:  `Edit a ticket's fields in your editor using YAML format`,
		RunE: func(cmd *cobra.Command, _ []string) error {
			app := appFromCmd(cmd)

			if ticketID == "" {
				selected, err := pickTicket(app)
				if err != nil {
					if errors.Is(err, ui.ErrSelectionCanceled) {
						return nil
					}

					return err
				}

				ticketID = selected
			}

			return tickets.EditTicket(app.Client, app.UI, ticketID)
		},
	}

	cmd.Flags().StringVar(&ticketID, "ticket-id", "", "the ID of the ticket to edit")

	return cmd
}
