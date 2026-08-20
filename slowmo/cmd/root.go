// Package cmd provides the cobra CLI commands for slowmo.
package cmd

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"

	"git.sr.ht/~mr_mattr/slowmonster/internal/version"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/client"
	slowmosync "git.sr.ht/~mr_mattr/slowmonster/slowmo/sync"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/tui"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/ui"
)

const (
	defaultAPIURL      = "https://slowmo.sh"
	defaultAPIPort     = 8443
	defaultEditor      = "vim"
	defaultHTTPBaseURL = "https://slowmonster.com"
)

var (
	// ErrAPIURLRequired is returned when the API URL is not configured.
	ErrAPIURLRequired = errors.New("api URL is required")
	// ErrAPIPortRequired is returned when the API port is not configured.
	ErrAPIPortRequired = errors.New("api port is required")
)

// NewRootCmd builds the complete command tree.
func NewRootCmd() *cobra.Command {
	var cfgFile string

	var verbose bool

	cmd := &cobra.Command{
		Use:     "slowmo",
		Short:   "A tracker of times and things",
		Version: version.String(),
		Long: `A tracker of the following:
  * times
  * things`,
		RunE: runRootTUI,
		PersistentPreRunE: func(cmd *cobra.Command, _ []string) error {
			app, err := initApp(cmd.Context(), cfgFile, verbose)
			if err != nil {
				return err
			}

			cmd.SetContext(context.WithValue(cmd.Context(), appKey{}, app))

			return nil
		},
		PersistentPostRunE: postRun,
	}

	cmd.PersistentFlags().StringVar(&cfgFile, "config", "", "config file (default is $XDG_CONFIG_HOME/slowmo/config.yaml; overrides $SLOWMO_CONFIG)")
	cmd.PersistentFlags().BoolVarP(&verbose, "verbose", "v", false, "enable verbose logging")

	cmd.AddCommand(
		newLoginCmd(),
		newLogoutCmd(),
		newSignupCmd(),
		newListCmd(),
		newClosedCmd(),
		newCurrentCmd(),
		newTimesCmd(),
		newVersionCmd(),
		withTicketSync(newCreateCmd()),
		withTicketSync(newNotesCmd()),
		withTicketSync(newStartCmd()),
		withTicketSync(newStopCmd()),
		withTicketSync(newAddCmd()),
		newAuthCmd(),
		newReportCmd(),
		newInvoiceCmd(),
		withTicketSync(newEditTimesCmd()),
		withTicketSync(newEditAmountsCmd()),
		withTicketSync(newReorderCmd()),
		newSyncCmd(),
	)

	return cmd
}

// runRootTUI launches the interactive ticket TUI for the bare `slowmo` command.
func runRootTUI(cmd *cobra.Command, _ []string) error {
	app := appFromCmd(cmd)

	allTickets, err := app.Client.GetTickets(cmd.Context())
	if err != nil {
		return fmt.Errorf("fetching tickets: %w", err)
	}

	m := tui.NewModel(cmd.Context(), allTickets, app.Client, app.UI)

	p := tea.NewProgram(m)
	if _, err := p.Run(); err != nil {
		return fmt.Errorf("TUI error: %w", err)
	}

	return nil
}

// postRun runs after a command's RunE succeeds: it refreshes the local sync
// files for ticket-mutating commands, then tears down the gRPC connection.
func postRun(cmd *cobra.Command, args []string) error {
	autoSync(cmd, appFromCmd(cmd))

	return closeAppConn(cmd, args)
}

// closeAppConn tears down the gRPC connection after a command completes.
func closeAppConn(cmd *cobra.Command, _ []string) error {
	app := appFromCmd(cmd)

	if err := app.Client.CloseConn(); err != nil {
		return fmt.Errorf("error closing connection: %w", err)
	}

	return nil
}

// Execute runs the root command.
func Execute() {
	if err := NewRootCmd().Execute(); err != nil {
		os.Exit(1)
	}
}

func initApp(ctx context.Context, cfgFile string, verbose bool) (*App, error) {
	if verbose {
		slog.SetDefault(slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{
			Level: slog.LevelDebug,
		})))
	}

	if err := setDefaultConfig(); err != nil {
		return nil, err
	}

	editorName := viper.GetString("editor")
	if editorName == "" {
		editorName = defaultEditor
	}

	u := ui.NewTerminal(editorName, time.Local) //nolint:gosmopolitan // default to local timezone

	if err := locateConfig(cfgFile); err != nil {
		return nil, err
	}

	if err := viper.ReadInConfig(); err == nil {
		slog.InfoContext(ctx, "using config file", "file", viper.ConfigFileUsed())
		u.Displayln("Using config file:", viper.ConfigFileUsed())
	}

	apiClient, err := newClient()
	if err != nil {
		return nil, fmt.Errorf("error setting up API connection: %w", err)
	}

	locStr := viper.GetString("local.location")

	location, err := getLocation(locStr)
	if err != nil {
		return nil, fmt.Errorf("bad time zone location given: %q: %w", locStr, err)
	}

	u.SetLocation(location)

	return &App{
		Client: apiClient,
		UI:     u,
	}, nil
}

// locateConfig wires up env-var overrides and tells viper where to find the
// config file. Precedence: --config flag > $SLOWMO_CONFIG > XDG search paths.
func locateConfig(cfgFile string) error {
	// Env-var overrides apply regardless of how the config file is located.
	viper.SetEnvPrefix("slowmo")
	viper.AutomaticEnv()

	// Read $SLOWMO_CONFIG directly (not via viper) because the path is needed to
	// bootstrap config loading, mirroring the XDG_CONFIG_HOME lookup below.
	if cfgFile == "" {
		cfgFile = os.Getenv("SLOWMO_CONFIG")
	}

	if cfgFile != "" {
		viper.SetConfigFile(cfgFile)

		return nil
	}

	configHome := os.Getenv("XDG_CONFIG_HOME")
	if configHome == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return fmt.Errorf("failed to get home dir: %w", err)
		}

		configHome = home + "/.config"
	}

	viper.AddConfigPath(configHome + "/slowmo")
	viper.AddConfigPath(".")
	viper.SetConfigName("config")

	return nil
}

func getLocation(locStr string) (*time.Location, error) {
	if locStr == "" {
		return time.Local, nil //nolint:gosmopolitan // default to local timezone
	}

	loc, err := time.LoadLocation(locStr)
	if err != nil {
		return nil, fmt.Errorf("failed to load location %q: %w", locStr, err)
	}

	return loc, nil
}

func newClient() (*client.Session, error) {
	baseURL := viper.GetString("api_url")
	if baseURL == "" {
		return nil, ErrAPIURLRequired
	}

	port := viper.GetInt("api_port")
	if port == 0 {
		return nil, ErrAPIPortRequired
	}

	tokenFile := viper.GetString("api_tokenfile")
	if tokenFile == "" {
		stateHome := os.Getenv("XDG_STATE_HOME")
		if stateHome == "" {
			home, err := os.UserHomeDir()
			if err != nil {
				return nil, fmt.Errorf("failed to get home dir: %w", err)
			}

			stateHome = home + "/.local/state"
		}

		tokenFile = stateHome + "/slowmo/token"
	}

	skipTLS := viper.GetBool("api_skip_tls")

	s, err := client.NewSession(baseURL, port, tokenFile, skipTLS)
	if err != nil {
		return nil, fmt.Errorf("error creating session: %w", err)
	}

	return s, nil
}

func setDefaultConfig() error {
	syncDir, err := slowmosync.DataDir()
	if err != nil {
		return fmt.Errorf("default sync dir: %w", err)
	}

	viper.SetDefault("api_url", defaultAPIURL)
	viper.SetDefault("api_port", defaultAPIPort)
	viper.SetDefault("http_base_url", defaultHTTPBaseURL)
	viper.SetDefault("sync_dir", syncDir)

	return nil
}
