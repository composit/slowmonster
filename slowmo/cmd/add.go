package cmd

import (
	"errors"
	"time"

	"github.com/spf13/cobra"

	"git.sr.ht/~mr_mattr/slowmonster/slowmo/tickets"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/ui"
)

// ErrAmountRequired is returned when the --amount flag is not provided.
var ErrAmountRequired = errors.New("required flag \"amount\" not set")

func newAddCmd() *cobra.Command {
	var ticketID int64

	var amount float64

	cmd := &cobra.Command{
		Use:   "add",
		Short: "add an amount to a ticket",
		Long:  `add an amount to a ticket`,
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

			if !cmd.Flags().Changed("amount") {
				return ErrAmountRequired
			}

			amountedAt := time.Now().UTC()

			return tickets.Add(app.Client, app.UI, ticketID, amount, amountedAt)
		},
	}

	cmd.Flags().Int64Var(&ticketID, "ticket-id", 0, "the ID of the ticket to add to")
	cmd.Flags().Float64Var(&amount, "amount", 0, "the amount to add")

	return cmd
}
