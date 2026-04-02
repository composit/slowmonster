package cmd

import (
	"github.com/spf13/cobra"

	"git.sr.ht/~mr_mattr/slowmonster/slowmo/auth"
)

func newLoginCmd() *cobra.Command {
	var username, password string

	cmd := &cobra.Command{
		Use:   "login",
		Short: "Log in to slowmonster",
		Long: `Log in to slowmonster using the username and password of an existing user.
Your session token is saved in $XDG_STATE_HOME/slowmo/token by default.
Currently, logged in sessions persist indefinitely.`,
		RunE: func(cmd *cobra.Command, _ []string) error {
			app := appFromCmd(cmd)

			return auth.Login(app.Client, app.UI, username, password)
		},
	}

	cmd.Flags().StringVar(&username, "username", "", "the username of the slowmonster user to log in as")

	return cmd
}
