package cmd

import (
	"github.com/spf13/cobra"

	"git.sr.ht/~mr_mattr/slowmonster/slowmo/tickets"
)

func newListCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "list open tickets",
		Long:  `list open tickets`,
		RunE: func(cmd *cobra.Command, _ []string) error {
			app := appFromCmd(cmd)

			return tickets.ListTickets(cmd.Context(), app.Client, app.UI)
		},
	}
}
