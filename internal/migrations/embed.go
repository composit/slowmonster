// Package migrations provides embedded database migration files.
package migrations

import "embed"

//go:embed *.sql

// FS contains the embedded SQL migration files.
var FS embed.FS
