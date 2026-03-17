// Package database provides database connection management.
package database

import (
	"github.com/jmoiron/sqlx"
	// driver for sqlx
	_ "github.com/lib/pq"
	"github.com/pkg/errors"
)

// DB is the shared database connection used throughout the application.
//
//nolint:gochecknoglobals // DB is the shared database connection used throughout the application
var DB *sqlx.DB

// SetDB connects to the database and sets the connection as a global var.
func SetDB(config *Config) error {
	var err error

	DB, err = sqlx.Connect(config.Driver, config.connectStr())
	if err != nil {
		return errors.Wrap(err, "failed connecting to the database")
	}

	return nil
}
