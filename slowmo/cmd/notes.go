package cmd

import (
	"errors"

	"github.com/spf13/cobra"

	"git.sr.ht/~mr_mattr/slowmonster/slowmo/tickets"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/ui"
)

func newNotesCmd() *cobra.Command {
	var ticketID string

	cmd := &cobra.Command{
		Use:   "notes",
		Short: "Edit a ticket's notes",
		Long:  `Open a ticket's notes in your editor and save any changes`,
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

			return tickets.EditNotes(cmd.Context(), app.Client, app.UI, ticketID)
		},
	}

	cmd.Flags().StringVar(&ticketID, "ticket-id", "", "the ID of the ticket to edit notes for")

	return cmd
}
