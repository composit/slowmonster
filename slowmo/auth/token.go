// Package auth provides authentication functionality for the slowmo CLI.
package auth

import (
	"fmt"
	"os"
	"path/filepath"
)

// tokenFilePermissions is the file permission mode for the token file.
const tokenFilePermissions = 0o600

// tokenDirPermissions is the directory permission mode for the token file's parent directory.
const tokenDirPermissions = 0o700

func writeToken(f, token string) error {
	if err := os.MkdirAll(filepath.Dir(f), tokenDirPermissions); err != nil {
		return fmt.Errorf("failed to create token directory: %w", err)
	}

	if err := os.WriteFile(f, []byte(token), tokenFilePermissions); err != nil {
		return fmt.Errorf("failed to write token file: %w", err)
	}

	return nil
}
