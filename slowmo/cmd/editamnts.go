package cmd

import (
	"github.com/spf13/cobra"

	"git.sr.ht/~mr_mattr/slowmonster/slowmo/tickets"
)

func newEditAmountsCmd() *cobra.Command {
	var ticketIDs, startTime, endTime string

	cmd := &cobra.Command{
		Use:   "edit-amounts",
		Short: "edits amounts",
		Long:  `edits amounts`,
		RunE: func(cmd *cobra.Command, _ []string) error {
			app := appFromCmd(cmd)

			ids, err := parseIDs(ticketIDs)
			if err != nil {
				return err
			}

			st, err := parseTime(startTime, app.UI.Location())
			if err != nil {
				return err
			}

			et, err := parseTime(endTime, app.UI.Location())
			if err != nil {
				return err
			}

			return tickets.EditAmounts(app.Client, app.UI, ids, st, et)
		},
	}

	cmd.Flags().StringVar(&ticketIDs, "ticket-ids", "", "comma-separated IDs of the tickets to include")
	cmd.Flags().StringVar(&startTime, "start", "", "start time")
	cmd.Flags().StringVar(&endTime, "end", "", "end time")

	return cmd
}
