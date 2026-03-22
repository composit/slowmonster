// Package main provides the database migration command for slowmonster.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"

	"github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/pgx/v5"
	_ "github.com/golang-migrate/migrate/v4/source/file"
	homedir "github.com/mitchellh/go-homedir"
	"github.com/spf13/viper"

	"git.sr.ht/~mr_mattr/slowmonster/internal/database"
)

func main() {
	ctx := context.Background()

	config, err := dbConfig(ctx)
	if err != nil {
		slog.ErrorContext(ctx, "failed getting db config", "error", err)
		os.Exit(1)
	}

	wd, err := os.Getwd()
	if err != nil {
		slog.ErrorContext(ctx, "failed finding the current working directory", "error", err)
		os.Exit(1)
	}

	m, err := migrate.New(
		"file://"+filepath.Join(wd, "internal", "migrations"),
		config.ConnectURL(),
	)
	if err != nil {
		slog.ErrorContext(ctx, "failed creating migrate instance", "error", err)
		os.Exit(1)
	}

	if errUp := m.Up(); errUp != nil && errUp != migrate.ErrNoChange {
		slog.ErrorContext(ctx, "failed migrating", "error", errUp)
		os.Exit(1)
	}
}

func dbConfig(ctx context.Context) (*database.Config, error) {
	if err := getConfig(ctx); err != nil {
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

func getConfig(ctx context.Context) error {
	home, err := homedir.Dir()
	if err != nil {
		return fmt.Errorf("failed to get home dir: %w", err)
	}

	viper.AddConfigPath(home)
	viper.AddConfigPath(".")
	viper.SetConfigName(".slowmosrv")
	viper.SetEnvPrefix("slowmosrv")
	viper.AutomaticEnv()

	if errRead := viper.ReadInConfig(); errRead == nil {
		slog.InfoContext(ctx, "using config file", "path", viper.ConfigFileUsed())
	}

	return nil
}
