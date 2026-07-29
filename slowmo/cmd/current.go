package cmd

import (
	"github.com/spf13/cobra"

	"git.sr.ht/~mr_mattr/slowmonster/slowmo/tickets"
)

func newCurrentCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "current",
		Short: "lists currently open times",
		Long:  `lists currently open times`,
		RunE: func(cmd *cobra.Command, _ []string) error {
			app := appFromCmd(cmd)

			return tickets.ListTimes(cmd.Context(), app.Client, app.UI)
		},
	}
}
