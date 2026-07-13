package browser_test

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"git.sr.ht/~mr_mattr/slowmonster/slowmo/browser"
)

// writeFakeLauncher installs an executable shell script named name into dir
// that records its argv to argsFile and then sleeps, simulating a launcher
// that stays attached to the browser process.
func writeFakeLauncher(t *testing.T, dir, name, argsFile string) {
	t.Helper()

	script := "#!/bin/sh\necho \"$@\" > " + argsFile + "\nsleep 10\n"

	if err := os.WriteFile(filepath.Join(dir, name), []byte(script), 0o755); err != nil { //nolint:gosec // test script must be executable
		t.Fatalf("write fake launcher: %v", err)
	}
}

func TestOpen_DoesNotWaitForLauncherExit(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("fake xdg-open launcher is linux-specific")
	}

	dir := t.TempDir()
	argsFile := filepath.Join(dir, "args")
	writeFakeLauncher(t, dir, "xdg-open", argsFile)
	t.Setenv("PATH", dir)

	const url = "https://example.com/activate?code=ABCD-EFGH"

	start := time.Now()

	if err := browser.Open(t.Context(), url); err != nil {
		t.Fatalf("Open: %v", err)
	}

	// The fake launcher sleeps 10s; Open must return without waiting for it.
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatalf("Open blocked for %v; want immediate return", elapsed)
	}

	// The detached launcher still runs: poll briefly for its argv record.
	deadline := time.Now().Add(5 * time.Second)

	for {
		b, err := os.ReadFile(argsFile) //nolint:gosec // path built from test temp dir
		if err == nil {
			if got := strings.TrimSpace(string(b)); got != url {
				t.Fatalf("launcher argv = %q, want %q", got, url)
			}

			return
		}

		if time.Now().After(deadline) {
			t.Fatalf("launcher never recorded argv: %v", err)
		}

		time.Sleep(10 * time.Millisecond)
	}
}

func TestOpen_NoLauncherFound(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("empty-PATH lookup failure is linux-specific (darwin's open(1) always exists)")
	}

	t.Setenv("PATH", t.TempDir())

	err := browser.Open(t.Context(), "https://example.com")
	if !errors.Is(err, browser.ErrNoLauncher) {
		t.Fatalf("Open error = %v, want ErrNoLauncher", err)
	}
}
