// Package auth provides authentication functionality for the slowmo CLI.
package auth

import (
	"os"
)

// tokenFilePermissions is the file permission mode for the token file.
const tokenFilePermissions = 0o600

func writeToken(f, token string) error {
	return os.WriteFile(f, []byte(token), tokenFilePermissions)
}
