package cmd

import (
	"github.com/spf13/cobra"

	"git.sr.ht/~mr_mattr/slowmonster/slowmo/tickets"
)

func newCreateCmd() *cobra.Command {
	var (
		description string
		parentID    string
	)

	cmd := &cobra.Command{
		Use:   "create",
		Short: "Create a ticket",
		Long:  `Create a new ticket`,
		RunE: func(cmd *cobra.Command, _ []string) error {
			app := appFromCmd(cmd)

			return tickets.Create(cmd.Context(), app.Client, app.UI, description, parentID)
		},
	}

	cmd.Flags().StringVar(&description, "description", "", "the description of the ticket to create")
	cmd.Flags().StringVar(&parentID, "parent", "", "parent ticket ID")

	return cmd
}
