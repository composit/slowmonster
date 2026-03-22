package auth

import (
	"fmt"
	"os"

	"git.sr.ht/~mr_mattr/slowmonster/slowmo/client"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/ui"
)

// Logout removes the saved session token file.
func Logout(c client.SessionClient, u ui.Interactor) error {
	if err := os.Remove(c.GetTokenFile()); err != nil {
		return fmt.Errorf("failed to remove token file: %w", err)
	}

	u.Displayln("Logged out")

	return nil
}
