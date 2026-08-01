package cmd

import (
	"github.com/spf13/cobra"

	"git.sr.ht/~mr_mattr/slowmonster/slowmo/auth"
)

func newSignupCmd() *cobra.Command {
	var username, password string

	cmd := &cobra.Command{
		Use:   "signup",
		Short: "Sign up to slowmonster",
		Long:  `Sign up to slowmonster with a new username and password.`,
		RunE: func(cmd *cobra.Command, _ []string) error {
			app := appFromCmd(cmd)

			return auth.Signup(cmd.Context(), app.Client, app.UI, username, password)
		},
	}

	cmd.Flags().StringVar(&username, "username", "", "the username of the slowmonster user to create")

	return cmd
}
