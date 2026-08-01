package cmd

import (
	"github.com/spf13/cobra"

	"git.sr.ht/~mr_mattr/slowmonster/slowmo/tickets"
)

func newReorderCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "reorder",
		Short: "Reorder ticket priorities",
		Long:  `Opens your editor with a list of open tickets. Reorder the lines to set new priorities.`,
		RunE: func(cmd *cobra.Command, _ []string) error {
			app := appFromCmd(cmd)

			return tickets.ReorderTickets(cmd.Context(), app.Client, app.UI)
		},
	}
}
