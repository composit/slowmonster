# Semver Version on Build/Deploy Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Stamp a semver version + UTC build time into every binary at build/deploy, auto-bumping the patch version via git tags in `scripts/deploy`, and expose it in the web UI footer, a new unauthenticated gRPC RPC, and the `slowmo` CLI.

**Architecture:** A new `internal/version` package holds `Version`/`BuildTime` variables injected via `-ldflags -X`. The server exposes them through a new `VersionServ.GetVersion` RPC (added to the auth `noAuth` allowlist); the web frontend reads the package directly via template funcs; the CLI prints its own values plus the server's. `scripts/deploy` computes the next `vX.Y.Z` tag (patch bump, reusing HEAD's tag on re-deploy), pushes it, and stamps the build.

**Tech Stack:** Go, protobuf/gRPC (`just generate`), Cobra, html/template, just, bash.

**Spec:** `docs/superpowers/specs/2026-07-29-version-number-design.md`

**Worktree:** `trees/version-number`. All commands run from the worktree root. Tools missing on the host are available via `nix-shell` (e.g. `protoc`).

**Repo conventions that apply here** (from the worktree `CLAUDE.md`):
- Every function takes `ctx context.Context` first — with two agreed, spec-documented exceptions: `internal/version` accessors (pure data, no downstream calls) and `slowmo/client` methods (the existing package convention uses `context.Background()` internally, e.g. `slowmo/client/reports.go`).
- `*.pb.go` files are generated — never hand-edit; run `just generate`.
- Commit messages follow the conventional style seen in `git log` (`feat(scope): ...`, `fix: ...`, `docs: ...`).
- **Lint before every commit** (learned in Task 1 review — the embedded code blocks are not guaranteed lint-clean): run `go tool golangci-lint run --config ~/.config/golangci-lint/golangci-lint.yml ./<changed>/...` and `go tool nilaway ./<changed>/...` on the packages you touched, and fix findings before committing. The repo's linters enforce: external test packages (`package foo_test`) where possible, `t.Parallel()` in tests unless suppressed with `//nolint:paralleltest // <reason>`, and `wsl`-style blank lines. Go test files in this plan's code blocks may need those adjustments.

---

### Task 1: `internal/version` package

**Files:**
- Create: `internal/version/version.go`
- Create: `internal/version/version_test.go`

- [ ] **Step 1: Write the failing test**

Create `internal/version/version_test.go`:

```go
package version

import (
	"testing"
	"time"
)

// setBuildInfo overrides the package variables for a test and restores them on
// cleanup. Tests using it must NOT call t.Parallel() — the variables are
// package globals.
func setBuildInfo(t *testing.T, v, bt string) {
	t.Helper()

	origV, origBT := Version, BuildTime
	t.Cleanup(func() {
		Version = origV
		BuildTime = origBT
	})

	Version = v
	BuildTime = bt
}

func TestStringWithBuildTime(t *testing.T) {
	setBuildInfo(t, "v1.2.3", "2026-07-29T18:04:11Z")

	want := "v1.2.3 (built 2026-07-29T18:04:11Z)"
	if got := String(); got != want {
		t.Errorf("String() = %q, want %q", got, want)
	}
}

func TestStringWithoutBuildTime(t *testing.T) {
	setBuildInfo(t, "dev", "")

	if got := String(); got != "dev" {
		t.Errorf("String() = %q, want %q", got, "dev")
	}
}

func TestBuildTimeParsed(t *testing.T) {
	setBuildInfo(t, "v1.2.3", "2026-07-29T18:04:11Z")

	got, ok := BuildTimeParsed()
	if !ok {
		t.Fatal("BuildTimeParsed() ok = false, want true")
	}

	want := time.Date(2026, 7, 29, 18, 4, 11, 0, time.UTC)
	if !got.Equal(want) {
		t.Errorf("BuildTimeParsed() = %v, want %v", got, want)
	}
}

func TestBuildTimeParsedEmpty(t *testing.T) {
	setBuildInfo(t, "dev", "")

	if _, ok := BuildTimeParsed(); ok {
		t.Error("BuildTimeParsed() ok = true for empty BuildTime, want false")
	}
}

func TestBuildTimeParsedInvalid(t *testing.T) {
	setBuildInfo(t, "dev", "not-a-time")

	if _, ok := BuildTimeParsed(); ok {
		t.Error("BuildTimeParsed() ok = true for invalid BuildTime, want false")
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `go test -race ./internal/version/`
Expected: FAIL — compile error, package `version` does not exist yet.

- [ ] **Step 3: Write the implementation**

Create `internal/version/version.go`:

```go
// Package version exposes the build version and build time stamped into the
// binary at build time via -ldflags -X.
package version

import "time"

// Set at build time, e.g.:
//
//	go build -ldflags "-X git.sr.ht/~mr_mattr/slowmonster/internal/version.Version=v1.2.3 \
//	  -X git.sr.ht/~mr_mattr/slowmonster/internal/version.BuildTime=2026-07-29T18:04:11Z"
//
//nolint:gochecknoglobals // -ldflags -X injection targets must be package variables
var (
	// Version is the semver build version ("dev" when not stamped).
	Version = "dev"
	// BuildTime is the RFC3339 UTC build timestamp (empty when not stamped).
	BuildTime = ""
)

// The functions below are pure accessors over build-time constants; they take
// no context.Context (documented exception in the design spec).

// String renders "v1.2.3 (built 2026-07-29T18:04:11Z)", omitting the
// parenthetical when BuildTime is unset.
func String() string {
	if BuildTime == "" {
		return Version
	}

	return Version + " (built " + BuildTime + ")"
}

// BuildTimeParsed parses BuildTime; ok is false when it is empty or invalid.
func BuildTimeParsed() (time.Time, bool) {
	t, err := time.Parse(time.RFC3339, BuildTime)
	if err != nil {
		return time.Time{}, false
	}

	return t, true
}
```

- [ ] **Step 4: Run test to verify it passes**

Run: `go test -race ./internal/version/`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add internal/version/
git commit -m "feat(version): add internal/version package for ldflags-stamped build info"
```

---

### Task 2: `api/version.proto` + code generation

**Files:**
- Create: `api/version.proto`
- Generated: `api/version.pb.go`, `api/version_grpc.pb.go` (via `just generate` — do not hand-edit)

No TDD for generated code; the handler in Task 3 is the tested consumer.

- [ ] **Step 1: Write the proto**

Create `api/version.proto` (mirrors the style of `api/session.proto`):

```proto
syntax = "proto3";
package api;
option go_package = "git.sr.ht/~mr_mattr/slowmonster/api";

service VersionServ {
  rpc GetVersion(GetVersionRequest) returns (GetVersionResponse) {}
}

message GetVersionRequest {}

message GetVersionResponse {
  string version = 1;
  string build_time = 2; // RFC3339 UTC; empty when unknown
}
```

`build_time` is a string, not `google.protobuf.Timestamp` — no proto in this repo uses well-known types; timestamps cross the API as strings (spec §2).

- [ ] **Step 2: Generate**

Run: `just generate`
(If `protoc` is missing on the host, run it via nix: `nix-shell -p protobuf protoc-gen-go protoc-gen-go-grpc --run 'just generate'`.)
Expected: `api/version.pb.go` and `api/version_grpc.pb.go` created; `git status` shows only those two new files (no diffs to other `*.pb.go`).

- [ ] **Step 3: Verify the tree still builds**

Run: `go build ./...`
Expected: no errors.

- [ ] **Step 4: Commit**

```bash
git add api/version.proto api/version.pb.go api/version_grpc.pb.go
git commit -m "feat(api): add VersionServ proto and generated code"
```

---

### Task 3: server handler, registration, and noAuth allowlist

**Files:**
- Create: `api/version_handler.go`
- Create: `api/version_handler_test.go`
- Modify: `api/server.go` (embed `UnimplementedVersionServServer`, lines 16–28)
- Modify: `cmd/server/main.go` (register service, ~line 139)
- Modify: `internal/auth/interceptor.go` (`noAuth` slice, lines 44–49)

- [ ] **Step 1: Write the failing test**

Create `api/version_handler_test.go`:

```go
package api //nolint:testpackage // matches the package convention of the other handler tests

import (
	"testing"

	"git.sr.ht/~mr_mattr/slowmonster/internal/version"
)

// TestGetVersion mutates the version package globals, so it must not run in
// parallel.
func TestGetVersion(t *testing.T) {
	origV, origBT := version.Version, version.BuildTime
	t.Cleanup(func() {
		version.Version = origV
		version.BuildTime = origBT
	})

	version.Version = "v1.2.3"
	version.BuildTime = "2026-07-29T18:04:11Z"

	s := &Server{}

	resp, err := s.GetVersion(t.Context(), &GetVersionRequest{})
	if err != nil {
		t.Fatalf("GetVersion() error = %v", err)
	}

	if got := resp.GetVersion(); got != "v1.2.3" {
		t.Errorf("Version = %q, want %q", got, "v1.2.3")
	}

	if got := resp.GetBuildTime(); got != "2026-07-29T18:04:11Z" {
		t.Errorf("BuildTime = %q, want %q", got, "2026-07-29T18:04:11Z")
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `go test -race -run TestGetVersion ./api/`
Expected: FAIL — `s.GetVersion` undefined (the `Server` struct does not yet embed `UnimplementedVersionServServer`, and no handler exists).

- [ ] **Step 3: Implement handler and embed the service**

Create `api/version_handler.go`:

```go
package api

import (
	"context"

	"git.sr.ht/~mr_mattr/slowmonster/internal/version"
)

// GetVersion reports the server's stamped build version and build time. It is
// on the auth interceptor's noAuth allowlist: it exposes nothing sensitive and
// must work before login (e.g. for `slowmo version`).
func (s *Server) GetVersion(_ context.Context, _ *GetVersionRequest) (*GetVersionResponse, error) {
	return &GetVersionResponse{
		Version:   version.Version,
		BuildTime: version.BuildTime,
	}, nil
}
```

In `api/server.go`, add the embed to the `Server` struct (alphabetical position, after `UnimplementedUserServServer`... the list is alphabetical A→U; `Version` sorts last):

```go
type Server struct {
	UnimplementedAmountServServer
	UnimplementedAuthServServer
	UnimplementedInvoiceServServer
	UnimplementedReportServServer
	UnimplementedSessionServServer
	UnimplementedTicketServServer
	UnimplementedTimeServServer
	UnimplementedUserServServer
	UnimplementedVersionServServer

	Auth           Authenticator
	PrivateKeyFile string
}
```

- [ ] **Step 4: Run test to verify it passes**

Run: `go test -race -run TestGetVersion ./api/`
Expected: PASS

- [ ] **Step 5: Register the service and allow unauthenticated access**

In `cmd/server/main.go`, `newGRPCServer`, add after `api.RegisterUserServServer(grpcServer, &s)` (line ~146):

```go
	api.RegisterVersionServServer(grpcServer, &s)
```

In `internal/auth/interceptor.go`, extend `noAuth`:

```go
var noAuth = []string{
	"/api.SessionServ/Create",
	"/api.UserServ/CreateUser",
	"/api.VersionServ/GetVersion",
	"/grpc.health.v1.Health/Check",
}
```

- [ ] **Step 6: Run the affected packages' tests**

Run: `go test -race ./api/ ./internal/auth/ ./cmd/...`
Expected: PASS

- [ ] **Step 7: Commit**

```bash
git add api/version_handler.go api/version_handler_test.go api/server.go cmd/server/main.go internal/auth/interceptor.go
git commit -m "feat(api): serve build version via unauthenticated VersionServ.GetVersion"
```

---

### Task 4: web UI footer

**Files:**
- Modify: `web/funcs.go` (add `formatBuildTime` + two FuncMap entries)
- Modify: `web/templates/layout.html` (footer template, lines 44–64)
- Modify: `web/static/style.css` (append `.app-version` rule)
- Modify: `web/funcs_internal_test.go` (add `formatBuildTime` tests)
- Create: `web/version_render_internal_test.go`

- [ ] **Step 1: Write the failing unit test for `formatBuildTime`**

Append to `web/funcs_internal_test.go`:

```go
func TestFormatBuildTime(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		input string
		want  string
	}{
		{name: "valid RFC3339", input: "2026-07-29T18:04:11Z", want: "2026-07-29 18:04 UTC"},
		{name: "non-UTC offset is normalized", input: "2026-07-29T20:04:11+02:00", want: "2026-07-29 18:04 UTC"},
		{name: "empty", input: "", want: ""},
		{name: "garbage", input: "not-a-time", want: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := formatBuildTime(tt.input); got != tt.want {
				t.Errorf("formatBuildTime(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `go test -race -run TestFormatBuildTime ./web/`
Expected: FAIL — `formatBuildTime` undefined.

- [ ] **Step 3: Implement the funcs**

In `web/funcs.go`:

Add the import `git.sr.ht/~mr_mattr/slowmonster/internal/version` to the import block.

Add below the existing layout constants (near `dateTimeLayout`):

```go
// buildTimeLayout is the display format for the stamped build time in the footer.
const buildTimeLayout = "2006-01-02 15:04"
```

Add the package-level function (e.g. after `templateFuncs`):

```go
// formatBuildTime renders an RFC3339 build timestamp as "2026-07-29 18:04 UTC".
// Returns "" for empty or unparseable input.
func formatBuildTime(rfc3339 string) string {
	t, err := time.Parse(time.RFC3339, rfc3339)
	if err != nil {
		return ""
	}

	return t.UTC().Format(buildTimeLayout) + " UTC"
}
```

Add two entries to the map returned by `templateFuncs()` (version info is process-global, so it is exposed via funcs rather than threaded through per-handler page data — spec §3):

```go
		"appVersion":   func() string { return version.Version },
		"appBuildTime": func() string { return formatBuildTime(version.BuildTime) },
```

- [ ] **Step 4: Run test to verify it passes**

Run: `go test -race -run TestFormatBuildTime ./web/`
Expected: PASS

- [ ] **Step 5: Write the failing render test**

Create `web/version_render_internal_test.go` (pattern: `web/nav_render_internal_test.go`):

```go
package web

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"git.sr.ht/~mr_mattr/slowmonster/internal/version"
)

// TestFooter_ShowsVersion verifies the footer renders the app version line.
// It reads (never mutates) the version globals, so it can run in parallel.
func TestFooter_ShowsVersion(t *testing.T) {
	t.Parallel()

	h := newTestHandlers(t, time.Now)

	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", http.NoBody)
	w := httptest.NewRecorder()

	h.render(w, r, "footer", pageData{})
	body := w.Body.String()

	if !strings.Contains(body, `class="app-version"`) {
		t.Fatalf("expected footer to contain the app-version element; got %q", body)
	}

	if !strings.Contains(body, version.Version) {
		t.Fatalf("expected footer to contain version %q; got %q", version.Version, body)
	}

	// BuildTime is unset in tests, so the separator must be absent.
	if strings.Contains(body, "·") {
		t.Fatalf("expected no build-time separator when BuildTime is empty; got %q", body)
	}
}
```

- [ ] **Step 6: Run test to verify it fails**

Run: `go test -race -run TestFooter_ShowsVersion ./web/`
Expected: FAIL — footer does not contain `app-version`.

- [ ] **Step 7: Add the footer markup and CSS**

In `web/templates/layout.html`, inside the `footer` define, add the version line directly after `{{template "account_menu" .}}` (before the `{{if not .TimezoneIsSet}}` block):

```html
  <div class="app-version">{{appVersion}}{{with appBuildTime}} · {{.}}{{end}}</div>
```

Append to `web/static/style.css`:

```css
.app-version {
  text-align: center;
  font-size: 0.72rem;
  color: var(--color-muted);
  padding: 0.5rem 0 4.5rem; /* bottom padding clears the fixed bottom nav */
}
```

- [ ] **Step 8: Run the web tests**

Run: `go test -race ./web/`
Expected: PASS (including the pre-existing render tests — the new footer line must not break them).

- [ ] **Step 9: Commit**

```bash
git add web/funcs.go web/funcs_internal_test.go web/templates/layout.html web/static/style.css web/version_render_internal_test.go
git commit -m "feat(web): show app version and build time in the footer"
```

---

### Task 5: gRPC client method

**Files:**
- Create: `slowmo/client/version.go`
- Modify: `slowmo/client/session.go` (Session struct fields ~line 25, `NewSession` client wiring ~line 66, `AttachClients` ~line 80)

No dedicated unit test: the method is a trivial passthrough (matching the untested siblings in `slowmo/client/reports.go` etc.); it is exercised through the Task 6 command tests (via the interface) and end-to-end at verification time.

- [ ] **Step 1: Implement**

Create `slowmo/client/version.go` (this package's convention is `context.Background()` internally and no ctx parameter — documented exception, see `reports.go`):

```go
package client

import (
	"context"
	"fmt"

	"git.sr.ht/~mr_mattr/slowmonster/api"
)

// VersionClient is the interface to the version API.
type VersionClient interface {
	ServerVersion() (*api.GetVersionResponse, error)
}

// ServerVersion returns the server's stamped build version information.
func (s *Session) ServerVersion() (*api.GetVersionResponse, error) {
	resp, err := s.version.GetVersion(context.Background(), &api.GetVersionRequest{})
	if err != nil {
		return nil, fmt.Errorf("calling GetVersion: %w", err)
	}

	return resp, nil
}
```

In `slowmo/client/session.go`:

Add to the `Session` struct (after `authsvc`):

```go
	version       api.VersionServClient
```

Add to `NewSession` (after `s.authsvc = api.NewAuthServClient(s.Conn)`):

```go
	s.version = api.NewVersionServClient(s.Conn)
```

Add to `AttachClients` (after `s.authsvc = api.NewAuthServClient(conn)`):

```go
	s.version = api.NewVersionServClient(conn)
```

- [ ] **Step 2: Build and test the package**

Run: `go build ./... && go test -race ./slowmo/client/`
Expected: PASS

- [ ] **Step 3: Commit**

```bash
git add slowmo/client/version.go slowmo/client/session.go
git commit -m "feat(slowmo): add ServerVersion client method"
```

---

### Task 6: `slowmo version` command + root `--version`

**Files:**
- Create: `slowmo/cmd/version.go`
- Create: `slowmo/cmd/version_test.go`
- Modify: `slowmo/cmd/root.go` (`NewRootCmd`: add `Version` field to the `cobra.Command` literal ~line 42, add `newVersionCmd()` to `AddCommand` ~line 65)

- [ ] **Step 1: Write the failing test**

Create `slowmo/cmd/version_test.go` (`errTestBoom` already exists in this package — `slowmo/cmd/report_test.go:15`):

```go
package cmd //nolint:testpackage // tests need access to unexported helpers

import (
	"strings"
	"testing"

	"git.sr.ht/~mr_mattr/slowmonster/api"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/testhelper"
)

type fakeVersionClient struct {
	resp *api.GetVersionResponse
	err  error
}

func (f *fakeVersionClient) ServerVersion() (*api.GetVersionResponse, error) {
	return f.resp, f.err
}

func TestRunVersionShowsClientAndServer(t *testing.T) {
	t.Parallel()

	fake := &fakeVersionClient{resp: &api.GetVersionResponse{
		Version:   "v1.2.3",
		BuildTime: "2026-07-29T18:04:11Z",
	}}
	u := testhelper.NewReturner()

	if err := runVersion(fake, u); err != nil {
		t.Fatalf("runVersion() error = %v", err)
	}

	out := u.Output()

	if !strings.Contains(out, "slowmo (client):") {
		t.Errorf("output missing client line; got %q", out)
	}

	if !strings.Contains(out, "v1.2.3 (built 2026-07-29T18:04:11Z)") {
		t.Errorf("output missing server version; got %q", out)
	}
}

func TestRunVersionServerWithoutBuildTime(t *testing.T) {
	t.Parallel()

	fake := &fakeVersionClient{resp: &api.GetVersionResponse{Version: "v1.2.3"}}
	u := testhelper.NewReturner()

	if err := runVersion(fake, u); err != nil {
		t.Fatalf("runVersion() error = %v", err)
	}

	if out := u.Output(); strings.Contains(out, "(built") {
		t.Errorf("expected no build-time parenthetical; got %q", out)
	}
}

func TestRunVersionServerUnavailableIsNotAnError(t *testing.T) {
	t.Parallel()

	fake := &fakeVersionClient{err: errTestBoom}
	u := testhelper.NewReturner()

	if err := runVersion(fake, u); err != nil {
		t.Fatalf("runVersion() error = %v, want nil (server errors are warnings)", err)
	}

	out := u.Output()

	if !strings.Contains(out, "slowmo (client):") {
		t.Errorf("client line must print even when server is down; got %q", out)
	}

	if !strings.Contains(out, "unavailable") {
		t.Errorf("output missing server warning; got %q", out)
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `go test -race -run TestRunVersion ./slowmo/cmd/`
Expected: FAIL — `runVersion` undefined.

- [ ] **Step 3: Implement the command**

Create `slowmo/cmd/version.go`:

```go
package cmd

import (
	"github.com/spf13/cobra"

	"git.sr.ht/~mr_mattr/slowmonster/api"
	"git.sr.ht/~mr_mattr/slowmonster/internal/version"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/ui"
)

// versionClient is the slice of the API client needed by the version command.
type versionClient interface {
	ServerVersion() (*api.GetVersionResponse, error)
}

func newVersionCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "print the client and server versions",
		Long:  `print the slowmo client's build version, then the server's`,
		RunE: func(cmd *cobra.Command, _ []string) error {
			app := appFromCmd(cmd)

			return runVersion(app.Client, app.UI)
		},
	}
}

// runVersion prints the client version, then the server's. A failure to reach
// the server is reported as a warning line, never an error: the client half of
// the output is still useful (spec: exit 0 when the server is unreachable).
func runVersion(vc versionClient, u ui.Interactor) error {
	u.Displayln("slowmo (client):", version.String())

	resp, err := vc.ServerVersion()
	if err != nil {
		u.Displayln("server:          unavailable:", err.Error())

		return nil
	}

	sv := resp.GetVersion()
	if bt := resp.GetBuildTime(); bt != "" {
		sv += " (built " + bt + ")"
	}

	u.Displayln("server:         ", sv)

	return nil
}
```

- [ ] **Step 4: Run test to verify it passes**

Run: `go test -race -run TestRunVersion ./slowmo/cmd/`
Expected: PASS

- [ ] **Step 5: Wire into the root command**

In `slowmo/cmd/root.go`, `NewRootCmd`:

Add the import `git.sr.ht/~mr_mattr/slowmonster/internal/version` to the import block.

Add a `Version` field to the `cobra.Command` literal (after `Long`); this enables `slowmo --version` — which Cobra handles before `PersistentPreRunE`, so it works with no config file at all:

```go
		Version: version.String(),
```

(Cobra would normally add `-v` as the shorthand for `--version`, but skips it because `-v` is already taken by `--verbose` — no conflict.)

Add `newVersionCmd(),` to the `cmd.AddCommand(...)` list, after `newCurrentCmd(),`. Do NOT wrap it in `withTicketSync` — it mutates nothing.

- [ ] **Step 6: Run the package tests**

Run: `go test -race ./slowmo/cmd/`
Expected: PASS

- [ ] **Step 7: Commit**

```bash
git add slowmo/cmd/version.go slowmo/cmd/version_test.go slowmo/cmd/root.go
git commit -m "feat(slowmo): add version command and --version flag"
```

---

### Task 7: stamp local builds in the justfile

**Files:**
- Modify: `justfile` (`build` recipe lines 52–63, `install` recipe lines 48–50)

No Go tests — verified by building and running a binary.

- [ ] **Step 1: Edit the recipes**

At the top of `justfile` (after the `compose_dir` line), add:

```make
version_pkg := "git.sr.ht/~mr_mattr/slowmonster/internal/version"
```

Replace the `install` recipe:

```make
# Install slowmo CLI locally
install:
    v="$(git describe --tags --match 'v*' --always --dirty)"; \
    bt="$(date -u +%FT%TZ)"; \
    go install -ldflags "-X {{ version_pkg }}.Version=$v -X {{ version_pkg }}.BuildTime=$bt" ./cmd/slowmo
```

Replace the `build` recipe:

```make
# Build server, migrate, and mcp binaries
build:
    mkdir -p build
    v="$(git describe --tags --match 'v*' --always --dirty)"; \
    bt="$(date -u +%FT%TZ)"; \
    ldflags="-extldflags \"-static\" -X {{ version_pkg }}.Version=$v -X {{ version_pkg }}.BuildTime=$bt"; \
    CGO_ENABLED=0 go build -ldflags "$ldflags" -o build/server ./cmd/server; \
    CGO_ENABLED=0 go build -ldflags "$ldflags" -o build/migrate ./cmd/migrate; \
    CGO_ENABLED=0 go build -ldflags "$ldflags" -o build/mcp ./cmd/mcp
```

(`--match 'v*'` keeps the abandoned `api/`-, `server/`-, `slowmo/`-prefixed tags out of `git describe` output.)

- [ ] **Step 2: Verify**

Run: `just build && ls -la build/`
Expected: three binaries built without error.

Run (builds the CLI with the same flags into the session scratchpad, NOT the user's GOPATH):

```bash
v="$(git describe --tags --match 'v*' --always --dirty)"
bt="$(date -u +%FT%TZ)"
go build -ldflags "-X git.sr.ht/~mr_mattr/slowmonster/internal/version.Version=$v -X git.sr.ht/~mr_mattr/slowmonster/internal/version.BuildTime=$bt" \
  -o "$SCRATCHPAD/slowmo" ./cmd/slowmo
"$SCRATCHPAD/slowmo" --version
```

(where `$SCRATCHPAD` is the session scratchpad directory)
Expected output shape: `slowmo version v0.0.1-<N>-g<sha>[-dirty] (built 2026-…Z)` — a real `git describe` value, not `dev`.

- [ ] **Step 3: Commit**

```bash
git add justfile
git commit -m "feat(build): stamp version and build time into local builds"
```

---

### Task 8: auto-bump + stamp in `scripts/deploy`

**Files:**
- Modify: `scripts/deploy` (version resolution lines 27–29, build block lines 31–42)

Bash bump logic is not unit-tested (agreed spec scope); it is validated with `bash -n`, shellcheck if available, and a dry-run of the version-computation snippet.

- [ ] **Step 1: Replace version resolution**

Replace lines 27–29 of `scripts/deploy` (the `# Resolve version from git` block) with:

```bash
# Resolve version: reuse HEAD's v* tag if present (re-deploy or manual
# minor/major bump), otherwise bump the patch of the latest v* tag, tag HEAD,
# and push the tag. A tag-push failure aborts before anything is built.
cd "$(git rev-parse --show-toplevel)"
git fetch --tags origin

version="$(git tag --points-at HEAD -l 'v*' | sort -V | tail -n1)"
if [ -z "$version" ]; then
  latest="$(git tag -l 'v*' --sort=-v:refname | head -n1)"
  if [ -z "$latest" ]; then
    version="v0.0.1"
  else
    IFS=. read -r major minor patch <<<"${latest#v}"
    version="v${major}.${minor}.$((patch + 1))"
  fi
  echo "==> Tagging $version ($(git rev-parse --short HEAD))..."
  git tag -a "$version" -m "deploy: $version ($(git rev-parse --short HEAD))"
  git push origin "$version"
fi

build_time="$(date -u +%FT%TZ)"
version_pkg="git.sr.ht/~mr_mattr/slowmonster/internal/version"
ldflags="-extldflags \"-static\" -X ${version_pkg}.Version=${version} -X ${version_pkg}.BuildTime=${build_time}"
```

(The prefixed legacy tags `api/v0.0.1` etc. don't match the `v*` pattern, so `git tag -l 'v*'` ignores them.)

- [ ] **Step 2: Use the ldflags in the build block**

Replace the three `go build` invocations (lines 34–42) with:

```bash
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build \
  -ldflags "$ldflags" \
  -o build/server ./cmd/server
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build \
  -ldflags "$ldflags" \
  -o build/migrate ./cmd/migrate
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build \
  -ldflags "$ldflags" \
  -o build/mcp ./cmd/mcp
```

Everything downstream (`s3://…/slowmonster/$version/…`, SSM `VERSION=`, comment) already interpolates `$version` and needs no change — the value simply becomes `v0.0.2` instead of a short SHA.

- [ ] **Step 3: Static checks**

Run: `bash -n scripts/deploy`
Expected: no output (syntax OK).

Run: `command -v shellcheck >/dev/null && shellcheck scripts/deploy || echo "shellcheck unavailable, skipped"`
Expected: no errors (info/style notes acceptable if they match the pre-existing baseline).

- [ ] **Step 4: Dry-run the bump logic**

Run (read-only — computes what the next version WOULD be, no tagging):

```bash
cd "$(git rev-parse --show-toplevel 2>/dev/null || pwd)"
latest="$(git tag -l 'v*' --sort=-v:refname | head -n1)"
IFS=. read -r major minor patch <<<"${latest#v}"
echo "latest=$latest next=v${major}.${minor}.$((patch + 1))"
```

Expected: `latest=v0.0.1 next=v0.0.2`.

- [ ] **Step 5: Commit**

```bash
git add scripts/deploy
git commit -m "feat(deploy): auto-bump semver tag and stamp version into binaries"
```

---

### Task 9: full verification sweep

**Files:** none new — runs the repo-wide quality gates.

- [ ] **Step 1: Format**

Run: `just format`
Expected: exits 0. If it reformats anything, include those files in the final commit.

- [ ] **Step 2: Lint (the repo's "all" lint)**

Run: `just lint`
Expected: clean. (Runs `golangci-lint` + `nilaway`. If a tool is missing on the host, use `nix-shell` per the repo instructions.)

- [ ] **Step 3: Full test suite**

Run: `just test`
Expected: all packages PASS.

(`just test-integration` needs a live Postgres via `just dev`; this feature touches no SQL, so the integration gate is not required — run it only if the environment already has the dev stack up.)

- [ ] **Step 4: Commit any formatting fallout**

```bash
git add -u
git commit -m "chore: formatting" # only if just format changed files; otherwise skip
```

---

## Verification against the spec (post-implementation)

End-to-end checks an implementer or reviewer can run after all tasks:

1. `$SCRATCHPAD/slowmo --version` → stamped `git describe` version (Task 7 step 2).
2. `just dev` + `grpcurl -plaintext localhost:50051 api.VersionServ/GetVersion` (if grpcurl available) → version JSON without any auth token; alternatively `$SCRATCHPAD/slowmo version` pointed at the dev server shows both lines.
3. Dev web UI footer shows the version line.
4. First real `just deploy staging` tags `v0.0.2`, pushes it, and the deployed footer/CLI report `v0.0.2` — this is the live validation of Task 8.
