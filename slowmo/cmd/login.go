package cmd

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"

	"git.sr.ht/~mr_mattr/slowmonster/slowmo/auth"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/browser"
	slowmosync "git.sr.ht/~mr_mattr/slowmonster/slowmo/sync"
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

			if err := doLogin(cmd.Context(), app, passwordMode, username, password); err != nil {
				return err
			}

			syncDir := viper.GetString("sync_dir")

			pullIfInitialized(app.UI, syncDir, "post-login sync", func() error {
				return slowmosync.Pull(cmd.Context(), app.Client, app.UI.Location(), syncDir)
			})

			return nil
		},
	}

	cmd.Flags().StringVar(&username, "username", "", "the username to log in as (used with --password)")
	cmd.Flags().BoolVar(&passwordMode, "password", false, "log in with username and password instead of the device-code flow")

	return cmd
}

// doLogin performs the actual authentication for the login command, choosing
// between the legacy password flow and the default device-code flow. On success
// the auth token has been written to the token file.
func doLogin(ctx context.Context, app *App, passwordMode bool, username, password string) error {
	if passwordMode {
		if err := auth.Login(ctx, app.Client, app.UI, username, password); err != nil {
			return fmt.Errorf("password login: %w", err)
		}

		return nil
	}

	baseURL := viper.GetString("http_base_url")
	if baseURL == "" {
		return ErrHTTPBaseURLRequired
	}

	host, err := os.Hostname()
	if err != nil {
		slog.WarnContext(ctx, "could not determine hostname for client name", "error", err)
	}

	if err := auth.DeviceCodeLogin(ctx, auth.DeviceCodeConfig{
		BaseURL:     baseURL,
		ClientName:  host,
		TokenFile:   app.Client.GetTokenFile(),
		OpenBrowser: func(u string) error { return browser.Open(ctx, u) },
	}, app.UI); err != nil {
		return fmt.Errorf("device-code login: %w", err)
	}

	return nil
}
