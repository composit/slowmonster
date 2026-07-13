package browser

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
	"syscall"
)

func launcherArgv(_ context.Context, url string) ([]string, error) {
	// Providers are tried in order; the first one present on PATH is
	// used. Mirrors the set used by github.com/cli/browser.
	providers := []string{"xdg-open", "x-www-browser", "www-browser", "wslview"}

	for _, provider := range providers {
		if path, lookErr := exec.LookPath(provider); lookErr == nil {
			return []string{path, url}, nil
		}
	}

	return nil, fmt.Errorf("%w: tried %s", ErrNoLauncher, strings.Join(providers, ", "))
}

// detachedSysProcAttr puts the launcher in its own session so terminal
// signals (e.g. ctrl-c on the CLI) never reach the browser.
func detachedSysProcAttr() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{Setsid: true}
}
