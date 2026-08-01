package cmd

import (
	"github.com/spf13/cobra"

	"git.sr.ht/~mr_mattr/slowmonster/slowmo/auth"
)

func newLogoutCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "logout",
		Short: "Log out of slowmonster",
		RunE: func(cmd *cobra.Command, _ []string) error {
			app := appFromCmd(cmd)

			return auth.Logout(cmd.Context(), app.Client, app.Client, app.UI)
		},
	}

	return cmd
}
