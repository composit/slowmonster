// Package auth provides authentication functionality for the slowmo CLI.
package auth

import (
	"fmt"
	"os"
)

// tokenFilePermissions is the file permission mode for the token file.
const tokenFilePermissions = 0o600

func writeToken(f, token string) error {
	if err := os.WriteFile(f, []byte(token), tokenFilePermissions); err != nil {
		return fmt.Errorf("failed to write token file: %w", err)
	}

	return nil
}
