package cmd

import (
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/spf13/cobra"

	"git.sr.ht/~mr_mattr/slowmonster/slowmo/tickets"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/ui"
)

// ErrInvalidAmount is returned when the user provides a non-numeric amount.
var ErrInvalidAmount = errors.New("invalid amount: must be a number")

func newAddCmd() *cobra.Command {
	var ticketID string

	var amount float64

	cmd := &cobra.Command{
		Use:   "add",
		Short: "add an amount to a ticket",
		Long:  `add an amount to a ticket`,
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

			if !cmd.Flags().Changed("amount") {
				var err error

				amount, err = getAmount(app.UI)
				if err != nil {
					return err
				}
			}

			amountedAt := time.Now().UTC()

			return tickets.Add(cmd.Context(), app.Client, app.UI, ticketID, amount, amountedAt)
		},
	}

	cmd.Flags().StringVar(&ticketID, "ticket-id", "", "the ID of the ticket to add to")
	cmd.Flags().Float64Var(&amount, "amount", 0, "the amount to add")

	return cmd
}

func getAmount(u ui.Interactor) (float64, error) {
	u.Display("Amount, please: ")

	result, err := u.Read()
	if err != nil {
		return 0, fmt.Errorf("failed to read amount: %w", err)
	}

	amount, err := strconv.ParseFloat(result, 64)
	if err != nil {
		return 0, ErrInvalidAmount
	}

	return amount, nil
}
