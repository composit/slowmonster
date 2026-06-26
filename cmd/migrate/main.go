// Package main provides the database migration command for slowmonster.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"os"

	"github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/pgx/v5"
	"github.com/golang-migrate/migrate/v4/source/iofs"
	"github.com/spf13/viper"

	"git.sr.ht/~mr_mattr/slowmonster/internal/database"
	"git.sr.ht/~mr_mattr/slowmonster/internal/migrations"
)

// configFileEnv is the environment variable used to set an explicit config file path.
const configFileEnv = "SLOWMOSRV_CONFIG_FILE"

func main() {
	ctx := context.Background()

	configFile := flag.String("config", "", "path to the config file (overrides the default search paths; falls back to $"+configFileEnv+")")

	flag.Parse()

	config, err := dbConfig(ctx, resolveConfigFile(*configFile))
	if err != nil {
		slog.ErrorContext(ctx, "failed getting db config", "error", err)
		os.Exit(1)
	}

	source, err := iofs.New(migrations.FS, ".")
	if err != nil {
		slog.ErrorContext(ctx, "failed creating migration source", "error", err)
		os.Exit(1)
	}

	m, err := migrate.NewWithSourceInstance("iofs", source, config.ConnectURL())
	if err != nil {
		slog.ErrorContext(ctx, "failed creating migrate instance", "error", err)
		os.Exit(1)
	}

	if errUp := m.Up(); errUp != nil && !errors.Is(errUp, migrate.ErrNoChange) {
		slog.ErrorContext(ctx, "failed migrating", "error", errUp)
		os.Exit(1)
	}
}

func dbConfig(ctx context.Context, configFile string) (*database.Config, error) {
	if err := getConfig(ctx, configFile); err != nil {
		return &database.Config{}, err
	}

	return &database.Config{
		User:     viper.GetString("db_user"),
		Password: viper.GetString("db_password"),
		DBName:   viper.GetString("db_dbname"),
		Host:     viper.GetString("db_host"),
		Port:     viper.GetInt("db_port"),
		SSLMode:  viper.GetString("db_sslmode"),
		Schema:   viper.GetString("db_schema"),
	}, nil
}

// resolveConfigFile picks the explicit config file path: the -config flag takes
// precedence, falling back to the SLOWMOSRV_CONFIG_FILE env var.
func resolveConfigFile(flagValue string) string {
	if flagValue != "" {
		return flagValue
	}

	return os.Getenv(configFileEnv)
}

func getConfig(ctx context.Context, configFile string) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return fmt.Errorf("failed to get home dir: %w", err)
	}

	viper.SetEnvPrefix("slowmosrv")
	viper.AutomaticEnv()

	if configFile != "" {
		// An explicit config file was requested; a read failure is fatal because
		// the operator clearly intended to load this file.
		viper.SetConfigFile(configFile)

		if errRead := viper.ReadInConfig(); errRead != nil {
			return fmt.Errorf("failed to read config file %q: %w", configFile, errRead)
		}

		slog.InfoContext(ctx, "using config file", "path", viper.ConfigFileUsed())

		return nil
	}

	viper.AddConfigPath(home)
	viper.AddConfigPath(".")
	viper.SetConfigName(".slowmosrv")

	if errRead := viper.ReadInConfig(); errRead == nil {
		slog.InfoContext(ctx, "using config file", "path", viper.ConfigFileUsed())
	}

	return nil
}
