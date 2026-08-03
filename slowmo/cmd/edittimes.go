package cmd

import (
	"strings"

	"github.com/spf13/cobra"

	"git.sr.ht/~mr_mattr/slowmonster/slowmo/tickets"
)

func newEditTimesCmd() *cobra.Command {
	var ticketIDs, startTime, endTime string

	cmd := &cobra.Command{
		Use:   "edit-times",
		Short: "edits times",
		Long:  `edits times`,
		RunE: func(cmd *cobra.Command, _ []string) error {
			app := appFromCmd(cmd)

			ids := parseIDs(ticketIDs)

			st, err := parseTime(startTime, app.UI.Location())
			if err != nil {
				return err
			}

			et, err := parseTime(endTime, app.UI.Location())
			if err != nil {
				return err
			}

			return tickets.EditTimes(cmd.Context(), app.Client, app.UI, ids, st, et)
		},
	}

	cmd.Flags().StringVar(&ticketIDs, "ticket-ids", "", "comma-separated IDs of the tickets to include")
	cmd.Flags().StringVar(&startTime, "start", "", "start time")
	cmd.Flags().StringVar(&endTime, "end", "", "end time")

	return cmd
}

func parseIDs(tIDs string) []string {
	if tIDs == "" {
		return []string{}
	}

	parts := strings.Split(tIDs, ",")

	ids := make([]string, 0, len(parts))
	for _, p := range parts {
		if s := strings.TrimSpace(p); s != "" {
			ids = append(ids, s)
		}
	}

	return ids
}
