package cmd

import (
	"errors"
	"log/slog"
	"os"

	"github.com/cli/browser"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"

	"git.sr.ht/~mr_mattr/slowmonster/slowmo/auth"
)

// ErrHTTPBaseURLRequired is returned when device-code login is invoked
// without http_base_url set.
var ErrHTTPBaseURLRequired = errors.New("http_base_url is required for device-code login (set in config or use --password)")

func newLoginCmd() *cobra.Command {
	var (
		username, password string
		passwordMode       bool
	)

	cmd := &cobra.Command{
		Use:   "login",
		Short: "Log in to slowmonster",
		Long: `Log in to slowmonster.

By default, login uses the device-code (browser handoff) flow, which
never asks the CLI for your password. Pass --password to use the
legacy username + password login instead (useful for local dev).`,
		RunE: func(cmd *cobra.Command, _ []string) error {
			app := appFromCmd(cmd)

			if passwordMode {
				return auth.Login(app.Client, app.UI, username, password)
			}

			baseURL := viper.GetString("http_base_url")
			if baseURL == "" {
				return ErrHTTPBaseURLRequired
			}

			host, err := os.Hostname()
			if err != nil {
				slog.WarnContext(cmd.Context(), "could not determine hostname for client name", "error", err)
			}

			return auth.DeviceCodeLogin(cmd.Context(), auth.DeviceCodeConfig{
				BaseURL:     baseURL,
				ClientName:  host,
				TokenFile:   app.Client.GetTokenFile(),
				OpenBrowser: browser.OpenURL,
			}, app.UI)
		},
	}

	cmd.Flags().StringVar(&username, "username", "", "the username to log in as (used with --password)")
	cmd.Flags().BoolVar(&passwordMode, "password", false, "log in with username and password instead of the device-code flow")

	return cmd
}
