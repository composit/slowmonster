// Package main provides the database migration command for slowmonster.
package main

import (
	"log/slog"
	"os"
	"path/filepath"

	"github.com/golang-migrate/migrate/v4"
	"github.com/golang-migrate/migrate/v4/database/postgres"
	_ "github.com/golang-migrate/migrate/v4/source/file"
	_ "github.com/lib/pq"
	homedir "github.com/mitchellh/go-homedir"
	"github.com/pkg/errors"
	"github.com/spf13/viper"

	"git.sr.ht/~mr_mattr/slowmonster/internal/database"
)

func main() {
	config, err := dbConfig()
	if err != nil {
		slog.Error("failed getting db config", "error", err)
		os.Exit(1)
	}

	if errSet := database.SetDB(config); errSet != nil {
		slog.Error("failed connecting to db", "error", errSet)
		os.Exit(1)
	}

	if database.DB == nil {
		slog.Error("database connection is nil after setup")
		os.Exit(1)
	}

	driver, err := postgres.WithInstance(database.DB.DB, &postgres.Config{})
	if err != nil {
		slog.Error("failed creating db driver", "error", err)
		os.Exit(1)
	}

	wd, err := os.Getwd()
	if err != nil {
		slog.Error("failed finding the current working directory", "error", err)
		os.Exit(1)
	}

	m, err := migrate.NewWithDatabaseInstance(
		"file://"+filepath.Join(wd, "internal", "migrations"),
		"postgres", driver)
	if err != nil {
		slog.Error("failed creating db instance", "error", err)
		os.Exit(1)
	}

	if errUp := m.Up(); errUp != nil {
		slog.Error("failed migrating", "error", errUp)
		os.Exit(1)
	}
}

func dbConfig() (*database.Config, error) {
	if err := getConfig(); err != nil {
		return &database.Config{}, err
	}

	return &database.Config{
		Driver:   viper.GetString("db_driver"),
		User:     viper.GetString("db_user"),
		Password: viper.GetString("db_password"),
		DBName:   viper.GetString("db_dbname"),
		Host:     viper.GetString("db_host"),
		Port:     viper.GetInt("db_port"),
		SSLMode:  viper.GetString("db_sslmode"),
	}, nil
}

func getConfig() error {
	home, err := homedir.Dir()
	if err != nil {
		return errors.Wrap(err, "failed to get home dir")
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
