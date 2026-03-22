package cmd

import (
	"time"

	"github.com/spf13/cobra"

	"git.sr.ht/~mr_mattr/slowmonster/slowmo/tickets"
)

func newAddCmd() *cobra.Command {
	var ticketID int64
	var amount float64

	cmd := &cobra.Command{
		Use:   "add",
		Short: "add an amount to a ticket",
		Long:  `add an amount to a ticket`,
		RunE: func(cmd *cobra.Command, _ []string) error {
			app := appFromCmd(cmd)
			amountedAt := time.Now().UTC()

			return tickets.Add(app.Client, app.UI, ticketID, amount, amountedAt)
		},
	}

	cmd.Flags().Int64Var(&ticketID, "ticket-id", 0, "the ID of the ticket to add to")
	cmd.Flags().Float64Var(&amount, "amount", 0, "the amount to add")
	_ = cmd.MarkFlagRequired("ticket-id")
	_ = cmd.MarkFlagRequired("amount")

	return cmd
}
