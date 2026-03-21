// Package main provides the database migration command for slowmonster.
package main

import (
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
	config, err := dbConfig()
	if err != nil {
		slog.Error("failed getting db config", "error", err)
		os.Exit(1)
	}

	wd, err := os.Getwd()
	if err != nil {
		slog.Error("failed finding the current working directory", "error", err)
		os.Exit(1)
	}

	m, err := migrate.New(
		"file://"+filepath.Join(wd, "internal", "migrations"),
		config.ConnectURL(),
	)
	if err != nil {
		slog.Error("failed creating migrate instance", "error", err)
		os.Exit(1)
	}

	if errUp := m.Up(); errUp != nil && errUp != migrate.ErrNoChange {
		slog.Error("failed migrating", "error", errUp)
		os.Exit(1)
	}
}

func dbConfig() (*database.Config, error) {
	if err := getConfig(); err != nil {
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

func getConfig() error {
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
		slog.Info("using config file", "path", viper.ConfigFileUsed())
	}

	return nil
}
