package auth

import (
	"context"
	"fmt"
	"log/slog"
	"os"

	"git.sr.ht/~mr_mattr/slowmonster/slowmo/client"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/ui"
)

// Logout best-effort revokes the current CLI token server-side, then
// removes the local token file regardless.
func Logout(ctx context.Context, c client.SessionClient, a client.AuthClient, u ui.Interactor) error {
	if a != nil {
		if err := a.RevokeCurrentToken(ctx); err != nil {
			slog.WarnContext(ctx, "revoke current token failed", "error", err)
			u.Displayln("Warning: could not revoke token server-side; remove it manually if needed.")
		}
	}

	if err := os.Remove(c.GetTokenFile()); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("failed to remove token file: %w", err)
	}

	u.Displayln("Logged out")

	return nil
}
