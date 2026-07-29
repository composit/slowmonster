// Package srvconfig locates and loads the slowmonster server config file.
//
// Search precedence: an explicit file (flag or env var) beats the XDG
// location ($XDG_CONFIG_HOME/slowmonster/config.yaml), which beats the
// legacy dotfile locations (~/.slowmosrv.yaml, ./.slowmosrv.yaml).
package srvconfig

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"

	"github.com/spf13/viper"
)

// ConfigHome returns the XDG base config directory: $XDG_CONFIG_HOME,
// falling back to $HOME/.config.
func ConfigHome(_ context.Context) (string, error) {
	if configHome := os.Getenv("XDG_CONFIG_HOME"); configHome != "" {
		return configHome, nil
	}

	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("failed to get home dir: %w", err)
	}

	return filepath.Join(home, ".config"), nil
}

// Load configures v's config search paths and reads the config file.
// If explicitFile is non-empty it is the only location tried, and a read
// failure is fatal. Otherwise the XDG location is preferred over the legacy
// dotfile locations, and a missing config file is not an error (env-only
// operation), but a present-but-unreadable file is.
func Load(ctx context.Context, v *viper.Viper, explicitFile string) error {
	if explicitFile != "" {
		// An explicit config file was requested; a read failure is fatal because
		// the operator clearly intended to load this file.
		v.SetConfigFile(explicitFile)

		if err := v.ReadInConfig(); err != nil {
			return fmt.Errorf("failed to read config file %q: %w", explicitFile, err)
		}

		slog.InfoContext(ctx, "using config file", "path", v.ConfigFileUsed())

		return nil
	}

	configHome, err := ConfigHome(ctx)
	if err != nil {
		return err
	}

	v.AddConfigPath(filepath.Join(configHome, "slowmonster"))
	v.SetConfigName("config")

	err = v.ReadInConfig()
	if err == nil {
		slog.InfoContext(ctx, "using config file", "path", v.ConfigFileUsed())

		return nil
	}

	var notFound viper.ConfigFileNotFoundError
	if !errors.As(err, &notFound) {
		return fmt.Errorf("failed to read config file: %w", err)
	}

	home, err := os.UserHomeDir()
	if err != nil {
		return fmt.Errorf("failed to get home dir: %w", err)
	}

	v.AddConfigPath(home)
	v.AddConfigPath(".")
	v.SetConfigName(".slowmosrv")

	err = v.ReadInConfig()
	if err == nil {
		slog.WarnContext(ctx, "using legacy config file location; move it to the XDG path",
			"path", v.ConfigFileUsed(),
			"preferred", filepath.Join(configHome, "slowmonster", "config.yaml"))

		return nil
	}

	if !errors.As(err, &notFound) {
		return fmt.Errorf("failed to read config file: %w", err)
	}

	// No config file anywhere: fine, operate on env vars alone.
	return nil
}
