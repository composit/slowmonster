package cmd

import (
	"github.com/spf13/cobra"

	"git.sr.ht/~mr_mattr/slowmonster/api"
	"git.sr.ht/~mr_mattr/slowmonster/internal/version"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/ui"
)

// versionClient is the slice of the API client needed by the version command.
type versionClient interface {
	ServerVersion() (*api.GetVersionResponse, error)
}

func newVersionCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "print the client and server versions",
		Long:  `print the slowmo client's build version, then the server's`,
		RunE: func(cmd *cobra.Command, _ []string) error {
			app := appFromCmd(cmd)

			return runVersion(app.Client, app.UI)
		},
	}
}

// runVersion prints the client version, then the server's. A failure to reach
// the server is reported as a warning line, never an error: the client half of
// the output is still useful (spec: exit 0 when the server is unreachable).
func runVersion(vc versionClient, u ui.Interactor) error {
	u.Displayln("slowmo (client):", version.String())

	resp, err := vc.ServerVersion()
	if err != nil {
		u.Displayln("server:          unavailable:", err.Error())

		return nil
	}

	sv := resp.GetVersion()
	if bt := resp.GetBuildTime(); bt != "" {
		sv += " (built " + bt + ")"
	}

	u.Displayln("server:         ", sv)

	return nil
}
