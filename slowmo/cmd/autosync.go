package cmd

import (
	"github.com/spf13/cobra"
	"github.com/spf13/viper"

	slowmosync "git.sr.ht/~mr_mattr/slowmonster/slowmo/sync"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/ui"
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

// mutatesTickets reports whether cmd is annotated as ticket-mutating.
func mutatesTickets(cmd *cobra.Command) bool {
	return cmd.Annotations[mutatesTicketsAnnotation] == annotationEnabled
}

// pullIfInitialized runs pull when the local sync directory has already been
// initialized, reporting any failure as a warning under warnLabel (never an
// error). It is a no-op when the sync dir is uninitialized, so users who never
// opted into the filesystem workflow are left untouched.
func pullIfInitialized(u ui.Interactor, syncDir, warnLabel string, pull func() error) {
	initialized, err := slowmosync.IsInitialized(syncDir)
	if err != nil {
		u.Displayln("warning: could not check sync state:", err)

		return
	}

	if !initialized {
		return
	}

	if err := pull(); err != nil {
		u.Displayln("warning: "+warnLabel+" failed:", err)
	}
}

// autoSync refreshes the local ticket/priorities/report files after a mutating
// command, when the local sync directory has already been initialized. The
// command has already succeeded by this point, so any sync failure is reported
// as a warning but never turned into a command error.
func autoSync(cmd *cobra.Command, app *App) {
	if !mutatesTickets(cmd) {
		return
	}

	syncDir := viper.GetString("sync_dir")

	pullIfInitialized(app.UI, syncDir, "auto-sync", func() error {
		return slowmosync.Pull(cmd.Context(), app.Client, app.UI.Location(), syncDir)
	})
}
