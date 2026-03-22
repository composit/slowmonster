package cmd

import (
	"os"

	"github.com/spf13/cobra"

	"git.sr.ht/~mr_mattr/slowmonster/slowmo/auth"
)

// logoutCmd represents the logout command
//
//nolint:gochecknoglobals // cobra command infrastructure
var logoutCmd = &cobra.Command{
	Use:   "logout",
	Short: "Log out of slowmonster",
	Long:  `Log out of slowmonster by removing the saved session token.`,
	Run: func(_ *cobra.Command, _ []string) {
		if err := auth.Logout(apiClient, u); err != nil {
			u.Displayln(err)
			os.Exit(1)
		}
	},
}

//nolint:gochecknoinits // cobra command registration
func init() {
	RootCmd.AddCommand(logoutCmd)
}
