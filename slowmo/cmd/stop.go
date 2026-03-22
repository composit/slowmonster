package cmd

import (
	"time"

	"github.com/spf13/cobra"

	"git.sr.ht/~mr_mattr/slowmonster/slowmo/tickets"
)

func newStopCmd() *cobra.Command {
	var timeID int64

	cmd := &cobra.Command{
		Use:   "stop",
		Short: "stop a ticket",
		Long:  `stop a ticket`,
		RunE: func(cmd *cobra.Command, _ []string) error {
			app := appFromCmd(cmd)
			stopTime := time.Now().UTC()

			return tickets.Stop(app.Client, app.UI, timeID, &stopTime)
		},
	}

	cmd.Flags().Int64Var(&timeID, "time-id", 0, "the ID of the time to stop")
	_ = cmd.MarkFlagRequired("time-id")

	return cmd
}
