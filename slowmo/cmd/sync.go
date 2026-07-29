package cmd

import (
	"github.com/spf13/cobra"
	"github.com/spf13/viper"

	"git.sr.ht/~mr_mattr/slowmonster/slowmo/sync"
)

func newSyncCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "sync",
		Short: "Synchronize tickets with the local filesystem",
		Long:  `Synchronize ticket data between the server and local YAML files for Vim-based editing.`,
	}

	cmd.AddCommand(
		newSyncPullCmd(),
		newSyncPushCmd(),
	)

	return cmd
}

func newSyncPullCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "pull",
		Short: "Pull all tickets from server to local filesystem",
		Long:  `Fetch all tickets from the server and write them as YAML files in the XDG data directory.`,
		RunE: func(cmd *cobra.Command, _ []string) error {
			app := appFromCmd(cmd)

			return sync.Pull(cmd.Context(), app.Client, app.UI.Location(), viper.GetString("sync_dir"))
		},
	}
}

func newSyncPushCmd() *cobra.Command {
	var filePath string

	cmd := &cobra.Command{
		Use:   "push",
		Short: "Push local ticket changes to server",
		Long:  `Read a local ticket.slowmo.yaml file, diff against the server, and push changes.`,
		RunE: func(cmd *cobra.Command, _ []string) error {
			app := appFromCmd(cmd)

			if filePath == "" {
				return cmd.Help()
			}

			return sync.Push(cmd.Context(), app.Client, filePath, app.UI.Location(), viper.GetString("sync_dir"))
		},
	}

	cmd.Flags().StringVar(&filePath, "file", "", "path to the ticket.slowmo.yaml file to push")

	return cmd
}
