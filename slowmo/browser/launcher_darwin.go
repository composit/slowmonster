package browser

import (
	"context"
	"syscall"
)

func launcherArgv(_ context.Context, url string) ([]string, error) {
	return []string{"open", url}, nil
}

// detachedSysProcAttr puts the launcher in its own session so terminal
// signals (e.g. ctrl-c on the CLI) never reach the browser.
func detachedSysProcAttr() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{Setsid: true}
}
