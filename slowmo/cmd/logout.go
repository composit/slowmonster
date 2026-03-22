package cmd

import (
	"github.com/spf13/cobra"

	"git.sr.ht/~mr_mattr/slowmonster/slowmo/auth"
)

func newLogoutCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "logout",
		Short: "Log out of slowmonster",
		Long:  `Log out of slowmonster by removing the saved session token.`,
		RunE: func(cmd *cobra.Command, _ []string) error {
			app := appFromCmd(cmd)

			return auth.Logout(app.Client, app.UI)
		},
	}
}
