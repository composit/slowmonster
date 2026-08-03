package cmd

import (
	"time"

	"github.com/spf13/cobra"

	"git.sr.ht/~mr_mattr/slowmonster/slowmo/tickets"
)

func newTimesCmd() *cobra.Command {
	var since, until string

	cmd := &cobra.Command{
		Use:   "times",
		Short: "list times started in a date range, newest first",
		Long:  `list times started in a date range, newest first (default: the past week)`,
		RunE: func(cmd *cobra.Command, _ []string) error {
			app := appFromCmd(cmd)

			s, u, err := timesRange(since, until, time.Now(), app.UI.Location())
			if err != nil {
				return err
			}

			return tickets.ListTimesRange(cmd.Context(), app.Client, app.UI, s, u)
		},
	}

	cmd.Flags().StringVar(&since, "since", "", "include times started at or after this time (2006-01-02T15:04:05 or 2006-01-02; default one week ago)")
	cmd.Flags().StringVar(&until, "until", "", "include times started before this time (same formats; default no upper bound)")

	return cmd
}
