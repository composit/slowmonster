// Package browser opens URLs in the user's web browser without waiting
// for the browser to exit. Launchers like xdg-open can stay attached to
// the browser process for its whole lifetime, so the child is started
// fully detached (own session, discarded stdio) and immediately released.
package browser

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
)

// ErrNoLauncher is returned when no browser launcher is available on
// this system.
var ErrNoLauncher = errors.New("no browser launcher found")

// Open launches the platform's browser launcher for url and returns as
// soon as the launcher process has started. It never waits for the
// launcher (or the browser it spawns) to exit.
func Open(ctx context.Context, url string) error {
	argv, err := launcherArgv(ctx, url)
	if err != nil {
		return err
	}

	// Deliberately not exec.CommandContext: the browser must outlive the
	// CLI (and any context cancellation) once launched.
	cmd := exec.Command(argv[0], argv[1:]...) //nolint:noctx,gosec // noctx: launched browser must survive ctx cancellation; G204: argv[0] comes from a fixed per-platform launcher list

	// nil stdio descriptors read from and write to os.DevNull, so a
	// freshly launched browser can't garble the terminal.
	cmd.SysProcAttr = detachedSysProcAttr()

	if startErr := cmd.Start(); startErr != nil {
		return fmt.Errorf("starting browser launcher %s: %w", argv[0], startErr)
	}

	if relErr := cmd.Process.Release(); relErr != nil {
		return fmt.Errorf("releasing browser launcher %s: %w", argv[0], relErr)
	}

	return nil
}
