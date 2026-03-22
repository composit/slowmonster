package cmd

import (
	"time"

	"github.com/spf13/cobra"

	"git.sr.ht/~mr_mattr/slowmonster/slowmo/tickets"
)

func newStartCmd() *cobra.Command {
	var ticketID int64

	cmd := &cobra.Command{
		Use:   "start",
		Short: "start a ticket",
		Long:  `Start a ticket`,
		RunE: func(cmd *cobra.Command, _ []string) error {
			app := appFromCmd(cmd)
			startTime := time.Now().UTC()

			return tickets.Start(app.Client, app.UI, ticketID, &startTime)
		},
	}

	cmd.Flags().Int64Var(&ticketID, "ticket-id", 0, "the ID of the ticket to start")
	_ = cmd.MarkFlagRequired("ticket-id")

	return cmd
}
