//go:build !linux && !darwin

package browser

import (
	"context"
	"fmt"
	"runtime"
	"syscall"
)

func launcherArgv(_ context.Context, _ string) ([]string, error) {
	return nil, fmt.Errorf("%w: unsupported platform %s", ErrNoLauncher, runtime.GOOS)
}

func detachedSysProcAttr() *syscall.SysProcAttr {
	return nil
}
