// Package database provides database connection management.
package database

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Pool is the shared database connection pool used throughout the application.
//
//nolint:gochecknoglobals // Pool is the shared database connection pool used throughout the application
var Pool *pgxpool.Pool

// SetPool connects to the database and sets the connection pool as a global var.
func SetPool(ctx context.Context, config *Config) error {
	var err error

	Pool, err = pgxpool.New(ctx, config.connectStr())
	if err != nil {
		return fmt.Errorf("failed connecting to the database: %w", err)
	}

	return nil
}
