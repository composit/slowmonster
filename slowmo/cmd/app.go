package cmd

import (
	"github.com/spf13/cobra"

	"git.sr.ht/~mr_mattr/slowmonster/slowmo/client"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/ui"
)

// App holds the shared dependencies for all CLI commands.
type App struct {
	Client *client.Session
	UI     ui.Interactor
}

type appKey struct{}

func appFromCmd(cmd *cobra.Command) *App {
	return cmd.Context().Value(appKey{}).(*App) //nolint:errcheck,forcetypeassert // panic on nil is intentional; app must be set by PersistentPreRunE
}
