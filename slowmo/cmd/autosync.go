package cmd

import (
	"fmt"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"

	slowmosync "git.sr.ht/~mr_mattr/slowmonster/slowmo/sync"
)

const (
	// mutatesTicketsAnnotation marks a command whose successful execution
	// changes server-side ticket data, so the local sync files (ticket YAML,
	// priorities, and reports) should be refreshed afterwards.
	mutatesTicketsAnnotation = "slowmo.mutatesTickets"

	// annotationEnabled is the value mutatesTicketsAnnotation carries when set.
	annotationEnabled = "true"
)

// withTicketSync marks cmd as ticket-mutating so that, after it succeeds, the
// root PersistentPostRunE refreshes the local sync files via a full pull.
func withTicketSync(cmd *cobra.Command) *cobra.Command {
	if cmd.Annotations == nil {
		cmd.Annotations = make(map[string]string)
	}

	cmd.Annotations[mutatesTicketsAnnotation] = annotationEnabled

	return cmd
}

// shouldAutoSync reports whether a successful run of cmd should trigger a local
// sync refresh: the command must be ticket-mutating and the sync directory must
// already be initialized (so non-sync users are never touched).
func shouldAutoSync(cmd *cobra.Command, syncDir string) (bool, error) {
	if cmd.Annotations[mutatesTicketsAnnotation] != annotationEnabled {
		return false, nil
	}

	initialized, err := slowmosync.IsInitialized(syncDir)
	if err != nil {
		return false, fmt.Errorf("checking sync initialization: %w", err)
	}

	return initialized, nil
}

// autoSync refreshes the local ticket/priorities/report files after a mutating
// command, when the local sync directory has already been initialized. The
// command has already succeeded by this point, so any sync failure is reported
// as a warning but never turned into a command error.
func autoSync(cmd *cobra.Command, app *App) {
	syncDir := viper.GetString("sync_dir")

	do, err := shouldAutoSync(cmd, syncDir)
	if err != nil {
		app.UI.Displayln("warning: could not check sync state:", err)

		return
	}

	if !do {
		return
	}

	if err := slowmosync.Pull(app.Client, app.UI.Location(), syncDir); err != nil {
		app.UI.Displayln("warning: auto-sync failed:", err)
	}
}
