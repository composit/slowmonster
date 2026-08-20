package cmd

import (
	"time"

	"github.com/spf13/cobra"

	"git.sr.ht/~mr_mattr/slowmonster/slowmo/tickets"
)

func newClosedCmd() *cobra.Command {
	var since, until string

	cmd := &cobra.Command{
		Use:   "closed",
		Short: "list recently closed tickets, newest first",
		Long:  `list tickets closed in a date range, newest first (default: the last 24 hours)`,
		RunE: func(cmd *cobra.Command, _ []string) error {
			app := appFromCmd(cmd)

			s, u, err := closedRange(since, until, time.Now(), app.UI.Location())
			if err != nil {
				return err
			}

			return tickets.ListClosedTickets(cmd.Context(), app.Client, app.UI, s, u)
		},
	}

	cmd.Flags().StringVar(&since, "since", "", "include tickets closed at or after this time (2006-01-02T15:04:05 or 2006-01-02; default 24 hours ago)")
	cmd.Flags().StringVar(&until, "until", "", "include tickets closed before this time (same formats; default no upper bound)")

	return cmd
}
