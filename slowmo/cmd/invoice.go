package cmd

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"git.sr.ht/~mr_mattr/slowmonster/slowmo/client"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/invoice"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/ui"
)

const (
	minInvoiceYear = 1900
	maxInvoiceYear = 2200
	monthMin       = 1
	monthMax       = 12
)

func newInvoiceCmd() *cobra.Command {
	var (
		ticketID string
		year     int
		month    int
	)

	cmd := &cobra.Command{
		Use:   "invoice",
		Short: "generate a monthly invoice for a ticket's direct children",
		RunE: func(cmd *cobra.Command, _ []string) error {
			app := appFromCmd(cmd)

			return runInvoice(cmd.Context(), app.Client, app.UI, app.Client, ticketID, year, month)
		},
	}

	cmd.Flags().StringVar(&ticketID, "ticket", "", "parent ticket ID (will prompt if omitted)")
	cmd.Flags().IntVar(&year, "year", 0, "calendar year (will prompt if omitted)")
	cmd.Flags().IntVar(&month, "month", 0, "calendar month 1-12 (will prompt if omitted)")

	return cmd
}

func runInvoice(ctx context.Context, tc client.TicketClient, u ui.Interactor, ic client.InvoiceClient, ticketID string, year, month int) error {
	if err := gatherInvoiceInputs(ctx, tc, u, &ticketID, &year, &month); err != nil {
		if errors.Is(err, ui.ErrSelectionCanceled) {
			return nil
		}

		return err
	}

	//nolint:gosec // year and month are calendar values well within int32 range
	inv, err := ic.GenerateInvoice(ctx, ticketID, int32(year), int32(month))
	if err != nil {
		return fmt.Errorf("generating invoice: %w", err)
	}

	if _, err := os.Stdout.Write(invoice.RenderText(inv, u.Location())); err != nil {
		return fmt.Errorf("writing invoice: %w", err)
	}

	return nil
}

// gatherInvoiceInputs prompts for any missing ticket/year/month values, updating
// them in place. A ui.ErrSelectionCanceled is propagated so the caller can treat
// it as a no-op.
func gatherInvoiceInputs(ctx context.Context, tc client.TicketClient, u ui.Interactor, ticketID *string, year, month *int) error {
	if *ticketID == "" {
		picked, err := pickTicket(ctx, tc, u)
		if err != nil {
			return err
		}

		*ticketID = picked
	}

	if *year == 0 {
		y, err := promptInt(u, "Year: ", minInvoiceYear, maxInvoiceYear)
		if err != nil {
			return err
		}

		*year = y
	}

	if *month == 0 {
		m, err := promptInt(u, "Month (1-12): ", monthMin, monthMax)
		if err != nil {
			return err
		}

		*month = m
	}

	return nil
}

// promptInt reads an integer in [min, max] from the user, looping until valid.
// Returns ui.ErrSelectionCanceled if the user closes input (EOF).
func promptInt(u ui.Interactor, prompt string, minVal, maxVal int) (int, error) {
	for {
		u.Display(prompt)

		s, err := u.Read()
		if err != nil {
			if errors.Is(err, io.EOF) {
				return 0, ui.ErrSelectionCanceled
			}

			return 0, fmt.Errorf("reading number: %w", err)
		}

		n, err := strconv.Atoi(strings.TrimSpace(s))
		if err != nil || n < minVal || n > maxVal {
			u.Displayf("must be an integer in [%d, %d]\n", minVal, maxVal)

			continue
		}

		return n, nil
	}
}
