# Auto-`sync pull` after login — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** After a successful `slowmo login`, automatically run a full `sync.Pull` — but only when the local sync dir is already initialized, and treating any pull failure as a warning rather than a login error.

**Architecture:** Extract the existing "pull if the sync dir is initialized, warn on failure" logic out of `cmd/autosync.go` into a small shared helper `pullIfInitialized`, with the actual pull passed in as a `pull func() error` seam (so it is unit-testable without a live gRPC client). Both the existing auto-sync path and the new post-login path call it. The login command's `RunE` invokes it after a successful login of either flow (device-code or `--password`).

**Tech Stack:** Go, Cobra + Viper CLI (`slowmo/cmd`), `slowmo/sync` (`Pull`, `IsInitialized`), `slowmo/ui` (`Interactor`).

**Working directory:** All paths below are relative to the worktree `trees/sync-pull-on-login/` (branch `sync-pull-on-login`). Run all commands from there.

---

## File Structure

- **Modify** `slowmo/cmd/autosync.go` — replace `shouldAutoSync` with two focused helpers: `mutatesTickets` (annotation predicate) and `pullIfInitialized` (initialized-check + pull + warn); rewrite `autoSync` to compose them.
- **Modify** `slowmo/cmd/autosync_test.go` — replace `TestShouldAutoSync` with `TestPullIfInitialized`; keep `TestMutatingCommandsAreAnnotated` unchanged.
- **Modify** `slowmo/cmd/login.go` — extract the two-branch login into `doLogin`, and after it succeeds call `pullIfInitialized` with a closure that runs `sync.Pull`.

---

## Task 1: Extract `pullIfInitialized` and refactor `autoSync`

**Files:**
- Modify: `slowmo/cmd/autosync.go`
- Test: `slowmo/cmd/autosync_test.go`

- [ ] **Step 1: Write the failing test**

In `slowmo/cmd/autosync_test.go`, first **delete** the existing `TestShouldAutoSync` function (lines 11-63 — the whole `func TestShouldAutoSync(t *testing.T) { ... }` block, including its `initializedDir` closure and three `t.Run` subtests). Leave `TestMutatingCommandsAreAnnotated` and `assertReportSubcommands` intact.

Then add this new test and the fake UI it needs. Add `"fmt"` to the import block if not already present (the existing imports are `os`, `path/filepath`, `testing`, and `github.com/spf13/cobra`; add `fmt` and `git.sr.ht/~mr_mattr/slowmonster/slowmo/ui`):

```go
// recordingUI is a ui.Interactor that captures Displayln output. Only Displayln
// is exercised by pullIfInitialized; the embedded nil interface makes the other
// methods present but unused.
type recordingUI struct {
	ui.Interactor
	lines []string
}

func (r *recordingUI) Displayln(args ...any) {
	r.lines = append(r.lines, fmt.Sprint(args...))
}

func TestPullIfInitialized(t *testing.T) {
	t.Parallel()

	initializedDir := func(t *testing.T) string {
		t.Helper()

		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, ".state.json"), []byte("{}"), 0o600); err != nil {
			t.Fatalf("writing state file: %v", err)
		}

		return dir
	}

	t.Run("runs pull when sync dir initialized", func(t *testing.T) {
		t.Parallel()

		called := false
		u := &recordingUI{}

		pullIfInitialized(u, initializedDir(t), "post-login sync", func() error {
			called = true

			return nil
		})

		if !called {
			t.Error("pullIfInitialized() did not run pull for an initialized dir")
		}

		if len(u.lines) != 0 {
			t.Errorf("pullIfInitialized() warned unexpectedly: %v", u.lines)
		}
	})

	t.Run("skips pull when sync dir uninitialized", func(t *testing.T) {
		t.Parallel()

		called := false
		u := &recordingUI{}

		pullIfInitialized(u, t.TempDir(), "post-login sync", func() error {
			called = true

			return nil
		})

		if called {
			t.Error("pullIfInitialized() ran pull for an uninitialized dir")
		}
	})

	t.Run("swallows pull error as a warning", func(t *testing.T) {
		t.Parallel()

		u := &recordingUI{}

		pullIfInitialized(u, initializedDir(t), "post-login sync", func() error {
			return errors.New("boom")
		})

		if len(u.lines) != 1 {
			t.Fatalf("pullIfInitialized() warnings = %v, want exactly one", u.lines)
		}

		if !strings.Contains(u.lines[0], "post-login sync failed") {
			t.Errorf("warning = %q, want it to mention %q", u.lines[0], "post-login sync failed")
		}
	})
}
```

Also add `"errors"` and `"strings"` to the test file's import block (used by the error-swallowing subtest).

- [ ] **Step 2: Run the test to verify it fails**

Run: `just test -run TestPullIfInitialized ./slowmo/cmd/...`
Expected: FAIL — compile error `undefined: pullIfInitialized`.

- [ ] **Step 3: Refactor `autosync.go` to add `pullIfInitialized` and `mutatesTickets`**

Replace the entire body of `slowmo/cmd/autosync.go` below the `const (...)` block. Specifically, delete `withTicketSync` is **kept**; delete `shouldAutoSync` and rewrite `autoSync`. The full file after editing:

```go
package cmd

import (
	"github.com/spf13/cobra"
	"github.com/spf13/viper"

	slowmosync "git.sr.ht/~mr_mattr/slowmonster/slowmo/sync"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/ui"
)

const (
	// mutatesTicketsAnnotation marks a command whose successful execution
	// changes server-side ticket data, so the local sync files (ticket YAML,
	// priorities, and reports) should be refreshed afterwards.
	mutatesTicketsAnnotation = "slowmo.mutatesTickets"

	// annotationEnabled is the value mutatesTicketsAnnotation carries when set.
	annotationEnabled = "true"
)

// withTicketSync marks cmd as ticket-mutating so that, after it succeeds, the
// root PersistentPostRunE refreshes the local sync files via a full pull.
func withTicketSync(cmd *cobra.Command) *cobra.Command {
	if cmd.Annotations == nil {
		cmd.Annotations = make(map[string]string)
	}

	cmd.Annotations[mutatesTicketsAnnotation] = annotationEnabled

	return cmd
}

// mutatesTickets reports whether cmd is annotated as ticket-mutating.
func mutatesTickets(cmd *cobra.Command) bool {
	return cmd.Annotations[mutatesTicketsAnnotation] == annotationEnabled
}

// pullIfInitialized runs pull when the local sync directory has already been
// initialized, reporting any failure as a warning under warnLabel (never an
// error). It is a no-op when the sync dir is uninitialized, so users who never
// opted into the filesystem workflow are left untouched.
func pullIfInitialized(u ui.Interactor, syncDir, warnLabel string, pull func() error) {
	initialized, err := slowmosync.IsInitialized(syncDir)
	if err != nil {
		u.Displayln("warning: could not check sync state:", err)

		return
	}

	if !initialized {
		return
	}

	if err := pull(); err != nil {
		u.Displayln("warning: "+warnLabel+" failed:", err)
	}
}

// autoSync refreshes the local ticket/priorities/report files after a mutating
// command, when the local sync directory has already been initialized. The
// command has already succeeded by this point, so any sync failure is reported
// as a warning but never turned into a command error.
func autoSync(cmd *cobra.Command, app *App) {
	if !mutatesTickets(cmd) {
		return
	}

	syncDir := viper.GetString("sync_dir")

	pullIfInitialized(app.UI, syncDir, "auto-sync", func() error {
		return slowmosync.Pull(app.Client, app.UI.Location(), syncDir)
	})
}
```

Note: `fmt` is no longer imported (the old `shouldAutoSync` used `fmt.Errorf`); the import block above omits it.

- [ ] **Step 4: Run the tests to verify they pass**

Run: `just test ./slowmo/cmd/...`
Expected: PASS — `TestPullIfInitialized` and `TestMutatingCommandsAreAnnotated` both pass; the package builds with no unused-import errors.

- [ ] **Step 5: Commit**

```bash
git add slowmo/cmd/autosync.go slowmo/cmd/autosync_test.go
git commit -m "$(cat <<'EOF'
slowmo/cmd: extract pullIfInitialized from autoSync

Split the "pull if the sync dir is initialized, warn on failure" logic
out of autoSync into a reusable helper with an injectable pull func, so
a post-login pull can reuse it.

🤖 Generated with [Claude Code](https://claude.com/claude-code)

Co-Authored-By: Claude Code <noreply@anthropic.com>
EOF
)"
```

---

## Task 2: Trigger a post-login pull in the login command

**Files:**
- Modify: `slowmo/cmd/login.go`

There is no unit test for this task: the change is wiring inside a Cobra `RunE`, and both login flows require network/browser interaction that the codebase already leaves untested (matching the existing test boundary). The behavior of the new call (`pullIfInitialized`) is covered by Task 1's tests.

- [ ] **Step 1: Extract `doLogin` and call `pullIfInitialized` after success**

Edit `slowmo/cmd/login.go`. Add two imports to the existing import block — `git.sr.ht/~mr_mattr/slowmonster/slowmo/sync` (aliased `slowmosync`) — and change the `RunE` closure plus add a `doLogin` helper.

Replace the `RunE` field (currently lines 33-56) with:

```go
		RunE: func(cmd *cobra.Command, _ []string) error {
			app := appFromCmd(cmd)

			if err := doLogin(cmd, app, passwordMode, username, password); err != nil {
				return err
			}

			syncDir := viper.GetString("sync_dir")

			pullIfInitialized(app.UI, syncDir, "post-login sync", func() error {
				return slowmosync.Pull(app.Client, app.UI.Location(), syncDir)
			})

			return nil
		},
```

Then add this function at the end of the file (after `newLoginCmd`):

```go
// doLogin performs the actual authentication for the login command, choosing
// between the legacy password flow and the default device-code flow. On success
// the auth token has been written to the token file.
func doLogin(cmd *cobra.Command, app *App, passwordMode bool, username, password string) error {
	if passwordMode {
		return auth.Login(app.Client, app.UI, username, password)
	}

	baseURL := viper.GetString("http_base_url")
	if baseURL == "" {
		return ErrHTTPBaseURLRequired
	}

	host, err := os.Hostname()
	if err != nil {
		slog.WarnContext(cmd.Context(), "could not determine hostname for client name", "error", err)
	}

	return auth.DeviceCodeLogin(cmd.Context(), auth.DeviceCodeConfig{
		BaseURL:     baseURL,
		ClientName:  host,
		TokenFile:   app.Client.GetTokenFile(),
		OpenBrowser: browser.OpenURL,
	}, app.UI)
}
```

The final import block for `slowmo/cmd/login.go` should be:

```go
import (
	"errors"
	"log/slog"
	"os"

	"github.com/cli/browser"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"

	"git.sr.ht/~mr_mattr/slowmonster/slowmo/auth"
	slowmosync "git.sr.ht/~mr_mattr/slowmonster/slowmo/sync"
)
```

- [ ] **Step 2: Verify the package builds and all cmd tests pass**

Run: `just test ./slowmo/cmd/...`
Expected: PASS — the package compiles and existing tests stay green.

- [ ] **Step 3: Commit**

```bash
git add slowmo/cmd/login.go
git commit -m "$(cat <<'EOF'
slowmo/cmd: pull tickets after a successful login

When the sync dir is already initialized, `slowmo login` now runs a full
sync pull after either login flow succeeds. Pull failures are warnings,
never login errors.

🤖 Generated with [Claude Code](https://claude.com/claude-code)

Co-Authored-By: Claude Code <noreply@anthropic.com>
EOF
)"
```

---

## Task 3: Full verification pass

**Files:** none (verification only)

- [ ] **Step 1: Run the full test suite**

Run: `just test`
Expected: PASS — `go test -race ./...` is green across the module.

- [ ] **Step 2: Lint the new code**

Run: `just lint`
Expected: PASS — `golangci-lint` and `nilaway` report no findings on the changed files. If `nilaway` flags the embedded-nil `recordingUI`, add a short `//nolint:nilaway` comment on the `recordingUI` struct with a note that only `Displayln` is exercised.

- [ ] **Step 3: Format**

Run: `just format`
Expected: no diff (or only gofumpt/goimports-normalized whitespace). If it produced changes, `git add -u && git commit -m "chore: gofumpt"`.

---

## Self-Review Notes

- **Spec coverage:** Requirement 1 (pull on success) → Task 2 Step 1. Req 2 (both flows) → `doLogin` handles password + device-code, and the pull runs after it regardless of branch. Req 3 (gate on initialized) → `pullIfInitialized`'s `IsInitialized` check (Task 1). Req 4 (warn, exit 0) → `pull()` error becomes a `Displayln` warning, `RunE` returns `nil`. Req 5 (no pull on failed login) → `doLogin` error early-returns before the pull. Testing section → Task 1 `TestPullIfInitialized` covers invoked/skipped/error-swallowed.
- **No double-pull:** `login` is not marked `withTicketSync`, so `autoSync` (called from `PersistentPostRunE`) early-returns via `!mutatesTickets(cmd)`.
- **Type consistency:** `pullIfInitialized(ui.Interactor, string, string, func() error)` is used identically in `autoSync`, the login `RunE`, and the test. `slowmosync.Pull(app.Client, app.UI.Location(), syncDir)` matches `sync.Pull(c PullClient, loc *time.Location, dataDirOverride string) error`.
