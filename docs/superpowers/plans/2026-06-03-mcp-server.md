# MCP Resource Server (`cmd/mcp`) Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Build the `cmd/mcp` binary — an MCP Streamable HTTP server that authenticates clients via OAuth 2.1 bearer tokens (issued by the AS landed in Plan 1) and exposes 19 tools covering full CRUD over slowmonster tickets, times, and amounts, plus `get_current_user`. Reference spec: `docs/superpowers/specs/2026-06-03-mcp-server-design.md` §3–§8.

**Architecture:** Stateless HTTP server (`cmd/mcp`) using `github.com/modelcontextprotocol/go-sdk/mcp` v1.6.1 for the Streamable HTTP transport and typed-tool registration. Each request: validate the bearer JWT against a cached JWKS, then build a per-request `slowmo/client.Session` whose `TokenProvider` returns the same bearer token. The session calls the existing slowmonster gRPC API. Errors translate from gRPC `status` codes into MCP errors. The slowmonster gRPC API gets one tiny extension — a new `GetCurrentUser` RPC + a `timezone` field on `User` — so the AI client can resolve "8 this morning" against the user's TZ.

**Tech Stack:** Go 1.26+, `github.com/modelcontextprotocol/go-sdk/mcp` v1.6.1, `github.com/dgrijalva/jwt-go` (existing, ES512 JWT validation), `github.com/jackc/pgx/v5` (only via existing internal packages), `github.com/google/uuid`, `github.com/spf13/viper`, `google.golang.org/grpc`, `slog` logging.

---

## File Structure

### New files

- `cmd/mcp/main.go` — Cobra-less entry point: Viper config, signal-based shutdown, wires `internal/mcpserver`.
- `internal/mcpserver/config.go` — `Config` struct + `Load()` from Viper with sensible defaults.
- `internal/mcpserver/server.go` — HTTP `http.Server` + Streamable HTTP handler + auth middleware + per-request `slowmo/client.Session` construction.
- `internal/mcpserver/auth.go` — Bearer-token validation: JWKS fetch + in-memory cache, ES512 signature check, `iss`/`aud`/`exp`/`scope` validation, scope-required helper.
- `internal/mcpserver/auth_test.go` — Unit tests for JWKS cache, claim validation, scope checks; uses an `httptest.Server` standing in for the slowmonster AS.
- `internal/mcpserver/resource_meta.go` — `GET /.well-known/oauth-protected-resource` handler.
- `internal/mcpserver/errors.go` — `grpcStatusToMCPError(err error) error` translation.
- `internal/mcpserver/errors_test.go` — Table-driven test covering all gRPC code mappings.
- `internal/mcpserver/user.go` — `get_current_user` tool.
- `internal/mcpserver/tickets.go` — 9 ticket tools.
- `internal/mcpserver/times.go` — 5 time tools.
- `internal/mcpserver/amounts.go` — 5 amount tools.
- `internal/mcpserver/register.go` — `RegisterAll(server *mcp.Server, getSession func(ctx context.Context) (*client.Session, error))` registers every tool.
- `internal/mcpserver/timeconv.go` — `parseRFC3339(s string) (int64, error)` and `formatUnixNano(int64) string` — used by every tool that touches timestamps.
- `internal/mcpserver/timeconv_test.go` — TDD tests for both helpers including UTC/local round-trips.

### Modified files

- `api/user.proto` — add `timezone` field to `User`; add `GetCurrentUser(google.protobuf.Empty) returns (User)` RPC. Regenerate `user.pb.go` / `user_grpc.pb.go` via `just generate`.
- `api/user_handler.go` — implement `GetCurrentUser`.
- `api/server.go` — confirm `Server` already embeds `UnimplementedUserServServer` (it does — no edit needed unless the regenerated code adds new methods that require the embed).
- `api/auth.go` — confirm the `noAuth` allowlist still excludes `GetCurrentUser` (the new RPC requires auth like everything else).
- `internal/auth/interceptor.go` — confirm `GetCurrentUser` is not in the noAuth allowlist; no code changes expected.
- `slowmo/client/session.go` — add `TokenProvider func() (string, error)` field to `Session`; use it instead of `os.ReadFile` when set.
- `slowmo/client/user.go` (NEW) — gRPC client wrapper for `GetCurrentUser`.
- `slowmo/client/session.go` — bind `NewUserServClient` on session construction (already happens at line 71 — just confirm).
- `go.mod` / `go.sum` — `go get github.com/modelcontextprotocol/go-sdk@v1.6.1`.
- `justfile` — add `mcp` build target alongside `server` and `migrate`; optionally an `mcp` recipe to run locally.

### Generated / regenerated files

- `api/user.pb.go` / `api/user_grpc.pb.go` — produced by `just generate` after editing `api/user.proto`. Never hand-edit.

---

## Task 1: Extend `User` proto with timezone + add `GetCurrentUser` RPC

**Files:**
- Modify: `api/user.proto`
- Regenerate: `api/user.pb.go`, `api/user_grpc.pb.go`

The MCP `get_current_user` tool needs the user's timezone so the AI client can resolve relative times. The current proto exposes no way to fetch the authenticated user's profile. We add a new RPC `GetCurrentUser` (takes empty, returns the User) and a `timezone` field on `User`.

- [ ] **Step 1: Edit `api/user.proto`.**

```proto
syntax = "proto3";
package api;
option go_package = "git.sr.ht/~mr_mattr/slowmonster/api";

service UserServ {
  rpc CreateUser(User) returns (User) {}
  rpc GetCurrentUser(GetCurrentUserRequest) returns (User) {}
}

message GetCurrentUserRequest {}

message User {
  string id = 1;
  string username = 2;
  string password = 3;
  int64 created_at = 4;
  int64 updated_at = 5;
  string timezone = 6;  // IANA name, empty string if user has not set one
}
```

(We use a local empty message instead of `google.protobuf.Empty` because no existing proto in this repo imports well-known types, and the existing `protoc` command in the justfile has no `-I` flag for the well-known types directory.)

- [ ] **Step 2: Regenerate.**

```bash
just generate
```

Expected: `api/user.pb.go` and `api/user_grpc.pb.go` are updated. No other files change.

- [ ] **Step 3: Confirm the regenerated `Server` still compiles.**

```bash
GOCACHE=$(pwd)/.cache/go-build go build ./api/...
```

If the regenerated `_grpc.pb.go` adds a `GetCurrentUser` method to `UserServServer`, the existing `Server` struct (which embeds `UnimplementedUserServServer`) automatically satisfies it via the unimplemented default. No code change needed — yet.

Expected: clean build.

- [ ] **Step 4: Commit.**

```bash
git add api/user.proto api/user.pb.go api/user_grpc.pb.go
git commit -m "feat(api): add GetCurrentUser RPC and timezone field to User"
```

---

## Task 2: Implement `GetCurrentUser` gRPC handler

**Files:**
- Modify: `api/user_handler.go`

The handler reads the user_id from context (set by the auth interceptor), looks up the user via `auth.GetUserByID`, and returns a `*api.User` with timezone populated.

- [ ] **Step 1: Read `api/user_handler.go` to understand the existing pattern.**

```bash
cat api/user_handler.go
```

You should see `CreateUser` and a `getUserIDFromContext` helper. The new method follows the same shape.

- [ ] **Step 2: Add `GetCurrentUser` to `api/user_handler.go`.**

Add at the bottom of the file (after the existing `CreateUser` method):

```go
// GetCurrentUser returns the authenticated user's profile.
func (s *Server) GetCurrentUser(ctx context.Context, _ *GetCurrentUserRequest) (*User, error) {
	userID, err := getUserIDFromContext(ctx)
	if err != nil {
		return nil, err
	}

	u, err := auth.GetUserByID(ctx, userID)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "lookup user: %s", err)
	}

	tz := ""
	if u.Timezone != nil {
		tz = *u.Timezone
	}

	return &User{
		Id:        u.ID.String(),
		Username:  u.Username,
		CreatedAt: u.CreatedAt.UnixNano(),
		UpdatedAt: u.UpdatedAt.UnixNano(),
		Timezone:  tz,
	}, nil
}
```

Add the imports if missing:

```go
"google.golang.org/grpc/codes"
"google.golang.org/grpc/status"

"git.sr.ht/~mr_mattr/slowmonster/internal/auth"
```

(Check the existing imports first — most of these are likely already present.)

- [ ] **Step 3: Build.**

```bash
GOCACHE=$(pwd)/.cache/go-build go build ./...
```

Expected: clean.

- [ ] **Step 4: Run tests.**

```bash
GOCACHE=$(pwd)/.cache/go-build go test ./api/...
```

Expected: existing tests still pass. We are not adding a unit test for this handler — it's a thin pass-through. The MCP integration test (Task 15) and the `slowmo` CLI exercise it end-to-end.

- [ ] **Step 5: Commit.**

```bash
git add api/user_handler.go
git commit -m "feat(api): implement GetCurrentUser handler"
```

---

## Task 3: Add `TokenProvider` to `slowmo/client.Session`

**Files:**
- Modify: `slowmo/client/session.go`

`Session.setRequestMetadata` currently reads the token from `s.TokenFile`. For MCP we need an in-memory source — we hold the bearer from the inbound HTTP request and want to forward it on the per-request gRPC call.

- [ ] **Step 1: Edit `slowmo/client/session.go`.**

Add a field to the `Session` struct (alongside `TokenFile`):

```go
// TokenProvider, when non-nil, is preferred over TokenFile. The MCP
// server uses this to forward the inbound bearer token without touching
// the filesystem. Set this on a Session that is otherwise constructed
// via NewSession; do not set both.
TokenProvider func() (string, error)
```

In `setRequestMetadata` (around line 144), change:

```go
	token, err := os.ReadFile(s.TokenFile)

	switch {
	case errors.Is(err, os.ErrNotExist):
		// no token file yet — expected before first login
	case err != nil:
		slog.WarnContext(ctx, "error reading auth token, no token set in request", "error", err)
	default:
		md.Append("token", string(token))
	}
```

to:

```go
	switch {
	case s.TokenProvider != nil:
		token, err := s.TokenProvider()
		if err != nil {
			slog.WarnContext(ctx, "TokenProvider error, no token set in request", "error", err)
			break
		}
		md.Append("token", token)

	default:
		token, err := os.ReadFile(s.TokenFile)
		switch {
		case errors.Is(err, os.ErrNotExist):
			// no token file yet — expected before first login
		case err != nil:
			slog.WarnContext(ctx, "error reading auth token, no token set in request", "error", err)
		default:
			md.Append("token", string(token))
		}
	}
```

- [ ] **Step 2: Build.**

```bash
GOCACHE=$(pwd)/.cache/go-build go build ./...
```

- [ ] **Step 3: Run existing slowmo client tests.**

```bash
GOCACHE=$(pwd)/.cache/go-build go test ./slowmo/client/...
```

Expected: PASS — the file-based path is the default and unchanged.

- [ ] **Step 4: Commit.**

```bash
git add slowmo/client/session.go
git commit -m "feat(slowmo): TokenProvider field on Session for in-memory auth"
```

---

## Task 4: Add `slowmo/client` wrapper for `GetCurrentUser`

**Files:**
- Create: `slowmo/client/user.go`

The MCP `get_current_user` tool calls this via the per-request session.

- [ ] **Step 1: Create `slowmo/client/user.go`.**

```go
package client

import (
	"context"
	"fmt"

	"git.sr.ht/~mr_mattr/slowmonster/api"
)

// UserClient is the interface to the user-profile API.
type UserClient interface {
	GetCurrentUser(ctx context.Context) (*api.User, error)
}

// GetCurrentUser calls the API to fetch the authenticated user's profile.
func (s *Session) GetCurrentUser(ctx context.Context) (*api.User, error) {
	u, err := s.users.GetCurrentUser(ctx, &api.GetCurrentUserRequest{})
	if err != nil {
		return nil, fmt.Errorf("get current user: %w", err)
	}

	return u, nil
}
```

(`s.users` already exists in `Session` — line 71 of `session.go`.)

- [ ] **Step 2: Build.**

```bash
GOCACHE=$(pwd)/.cache/go-build go build ./...
```

Expected: clean.

- [ ] **Step 3: Commit.**

```bash
git add slowmo/client/user.go
git commit -m "feat(slowmo): client wrapper for GetCurrentUser"
```

---

## Task 5: Add the MCP SDK dependency + scaffold `cmd/mcp`

**Files:**
- Modify: `go.mod`, `go.sum`
- Create: `cmd/mcp/main.go`
- Create: `internal/mcpserver/config.go`

We add the official Go SDK and write a stub main that loads config and exits — no server yet. Subsequent tasks wire in the real server.

- [ ] **Step 1: Add the SDK.**

```bash
GOMODCACHE=$(pwd)/.cache/go-mod go get github.com/modelcontextprotocol/go-sdk/mcp@v1.6.1
GOCACHE=$(pwd)/.cache/go-build GOMODCACHE=$(pwd)/.cache/go-mod go mod tidy
```

Expected: `go.mod` gains the require, `go.sum` updates. If `v1.6.1` is no longer available, take the latest `v1.x.y` (check `go list -m -versions github.com/modelcontextprotocol/go-sdk/mcp`) and adjust the version in this task and Tasks 8, 9–12.

- [ ] **Step 2: Create `internal/mcpserver/config.go`.**

```go
// Package mcpserver implements slowmonster's MCP Resource Server.
package mcpserver

import (
	"fmt"
	"strings"

	"github.com/spf13/viper"
)

// Config holds the runtime configuration for the MCP server.
type Config struct {
	Listen            string   // bind address, e.g. ":9090"
	PublicURL         string   // external base URL, e.g. "https://mcp.example.com/"
	ASIssuer          string   // OAuth issuer URL the AS publishes
	ASMetadataURL     string   // .well-known/oauth-authorization-server URL (derived from ASIssuer)
	JWKSURL           string   // JWKS URL (also derivable)
	GRPCHost          string
	GRPCPort          int
	GRPCSkipTLS       bool
	TLSCert           string
	TLSKey            string
	ScopesSupported   []string
}

// Load reads SLOWMCP_* env vars into a Config. Required fields are validated.
func Load() (Config, error) {
	v := viper.New()
	v.SetEnvPrefix("SLOWMCP")
	v.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))
	v.AutomaticEnv()

	v.SetDefault("listen", ":9090")
	v.SetDefault("grpc.skip_tls", false)
	v.SetDefault("scopes_supported", []string{"slowmo.read", "slowmo.write"})

	cfg := Config{
		Listen:          v.GetString("listen"),
		PublicURL:       strings.TrimRight(v.GetString("public_url"), "/") + "/",
		ASIssuer:        v.GetString("as_issuer"),
		GRPCHost:        v.GetString("grpc.host"),
		GRPCPort:        v.GetInt("grpc.port"),
		GRPCSkipTLS:     v.GetBool("grpc.skip_tls"),
		TLSCert:         v.GetString("tls.cert"),
		TLSKey:          v.GetString("tls.key"),
		ScopesSupported: v.GetStringSlice("scopes_supported"),
	}

	if cfg.PublicURL == "/" {
		return Config{}, fmt.Errorf("SLOWMCP_PUBLIC_URL is required")
	}
	if cfg.ASIssuer == "" {
		return Config{}, fmt.Errorf("SLOWMCP_AS_ISSUER is required")
	}
	if cfg.GRPCHost == "" {
		return Config{}, fmt.Errorf("SLOWMCP_GRPC_HOST is required")
	}
	if cfg.GRPCPort == 0 {
		return Config{}, fmt.Errorf("SLOWMCP_GRPC_PORT is required")
	}

	cfg.ASMetadataURL = strings.TrimRight(cfg.ASIssuer, "/") + "/.well-known/oauth-authorization-server"
	cfg.JWKSURL = strings.TrimRight(cfg.ASIssuer, "/") + "/oauth/jwks"

	return cfg, nil
}
```

- [ ] **Step 3: Create `cmd/mcp/main.go` (stub).**

```go
// Package main provides the slowmonster MCP Resource Server.
package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"git.sr.ht/~mr_mattr/slowmonster/internal/logging"
	"git.sr.ht/~mr_mattr/slowmonster/internal/mcpserver"
)

func main() {
	slog.SetDefault(slog.New(logging.NewContextHandler(slog.NewTextHandler(os.Stdout, nil))))

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	cfg, err := mcpserver.Load()
	if err != nil {
		slog.ErrorContext(ctx, "config load", "error", err)
		os.Exit(1)
	}

	slog.InfoContext(ctx, "mcp server config loaded",
		"listen", cfg.Listen,
		"public_url", cfg.PublicURL,
		"as_issuer", cfg.ASIssuer,
	)

	// Server wired up in Task 8.
	_ = ctx
}
```

- [ ] **Step 4: Build.**

```bash
GOCACHE=$(pwd)/.cache/go-build go build ./cmd/mcp/
```

Expected: builds; binary at `cmd/mcp/mcp` (or `./mcp`). Don't run it — config will fail without env vars.

- [ ] **Step 5: Commit.**

```bash
git add go.mod go.sum cmd/mcp/main.go internal/mcpserver/config.go
git commit -m "feat(mcp): config + main scaffold + SDK dependency"
```

---

## Task 6: Error mapping (TDD)

**Files:**
- Create: `internal/mcpserver/errors.go`
- Create: `internal/mcpserver/errors_test.go`

Pure function. TDD.

- [ ] **Step 1: Write the failing test.**

```go
package mcpserver

import (
	"errors"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestGRPCStatusToMCPError(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name      string
		in        error
		wantCode  string
		wantMatch string // substring of returned error message
	}{
		{"nil", nil, "", ""},
		{"NotFound", status.Error(codes.NotFound, "ticket abc not found"), "not_found", "ticket abc not found"},
		{"InvalidArgument", status.Error(codes.InvalidArgument, "bad uuid"), "invalid_input", "bad uuid"},
		{"Unimplemented", status.Error(codes.Unimplemented, "DeleteTicket"), "unimplemented", "DeleteTicket"},
		{"Unauthenticated", status.Error(codes.Unauthenticated, "expired"), "unauthenticated", "expired"},
		{"PermissionDenied", status.Error(codes.PermissionDenied, "scope missing"), "permission_denied", "scope missing"},
		{"Internal", status.Error(codes.Internal, "db down"), "internal", "db down"},
		{"non-grpc", errors.New("random plain error"), "internal", "random plain error"},
	}

	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := GRPCStatusToMCPError(tc.in)
			if tc.in == nil {
				if got != nil {
					t.Fatalf("nil input must produce nil output, got %v", got)
				}
				return
			}

			if got == nil {
				t.Fatalf("non-nil input must produce non-nil output")
			}

			var mcpErr *Error
			if !errors.As(got, &mcpErr) {
				t.Fatalf("returned error is not *Error: %T", got)
			}

			if mcpErr.Code != tc.wantCode {
				t.Fatalf("code = %q, want %q", mcpErr.Code, tc.wantCode)
			}

			if tc.wantMatch != "" && !contains(mcpErr.Message, tc.wantMatch) {
				t.Fatalf("message %q did not contain %q", mcpErr.Message, tc.wantMatch)
			}
		})
	}
}

func contains(s, sub string) bool {
	return len(s) >= len(sub) && (s == sub || (len(s) > 0 && (indexOf(s, sub) >= 0)))
}

func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}
```

- [ ] **Step 2: Run, see it fail.**

```bash
GOCACHE=$(pwd)/.cache/go-build go test ./internal/mcpserver/ -run TestGRPCStatusToMCPError -v
```

Expected: FAIL with `undefined: GRPCStatusToMCPError` / `undefined: Error`.

- [ ] **Step 3: Implement `internal/mcpserver/errors.go`.**

```go
package mcpserver

import (
	"errors"
	"fmt"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// Error is the MCP-side error returned by tool handlers. The SDK
// surfaces Code in the tool error payload and Message in human-facing
// content.
type Error struct {
	Code    string
	Message string
}

// Error implements the error interface.
func (e *Error) Error() string {
	return fmt.Sprintf("%s: %s", e.Code, e.Message)
}

// GRPCStatusToMCPError converts an error returned by a gRPC call into an
// *Error suitable for surfacing in an MCP tool result. nil maps to nil.
// Non-gRPC errors map to "internal".
func GRPCStatusToMCPError(err error) error {
	if err == nil {
		return nil
	}

	st, ok := status.FromError(err)
	if !ok {
		return &Error{Code: "internal", Message: err.Error()}
	}

	switch st.Code() {
	case codes.NotFound:
		return &Error{Code: "not_found", Message: st.Message()}
	case codes.InvalidArgument:
		return &Error{Code: "invalid_input", Message: st.Message()}
	case codes.Unimplemented:
		return &Error{Code: "unimplemented", Message: st.Message()}
	case codes.Unauthenticated:
		return &Error{Code: "unauthenticated", Message: st.Message()}
	case codes.PermissionDenied:
		return &Error{Code: "permission_denied", Message: st.Message()}
	case codes.AlreadyExists:
		return &Error{Code: "already_exists", Message: st.Message()}
	default:
		return &Error{Code: "internal", Message: st.Message()}
	}
}

// asMCPError returns the *Error embedded in err, or nil if err is not an *Error.
func asMCPError(err error) *Error {
	var e *Error
	if errors.As(err, &e) {
		return e
	}
	return nil
}
```

- [ ] **Step 4: Run, see it pass.**

```bash
GOCACHE=$(pwd)/.cache/go-build go test ./internal/mcpserver/ -run TestGRPCStatusToMCPError -v
```

Expected: 8 PASS.

- [ ] **Step 5: Commit.**

```bash
git add internal/mcpserver/errors.go internal/mcpserver/errors_test.go
git commit -m "feat(mcp): gRPC status to MCP error mapping"
```

---

## Task 7: Time-conversion helpers (TDD)

**Files:**
- Create: `internal/mcpserver/timeconv.go`
- Create: `internal/mcpserver/timeconv_test.go`

All tools take/return RFC 3339 timestamps; the gRPC API uses `int64` UnixNano. Pure functions, perfect for TDD.

- [ ] **Step 1: Write the failing test.**

```go
package mcpserver

import (
	"testing"
	"time"
)

func TestParseRFC3339(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		in      string
		wantNS  int64
		wantErr bool
	}{
		{"utc_zulu", "2026-06-03T08:00:00Z", time.Date(2026, 6, 3, 8, 0, 0, 0, time.UTC).UnixNano(), false},
		{"with_offset", "2026-06-03T08:00:00-04:00", time.Date(2026, 6, 3, 12, 0, 0, 0, time.UTC).UnixNano(), false},
		{"with_nanos", "2026-06-03T08:00:00.123456789Z", time.Date(2026, 6, 3, 8, 0, 0, 123456789, time.UTC).UnixNano(), false},
		{"empty", "", 0, true},
		{"garbage", "not-a-time", 0, true},
	}

	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := parseRFC3339(tc.in)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error, got %d", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tc.wantNS {
				t.Fatalf("got %d, want %d", got, tc.wantNS)
			}
		})
	}
}

func TestFormatUnixNano(t *testing.T) {
	t.Parallel()

	ns := time.Date(2026, 6, 3, 8, 0, 0, 0, time.UTC).UnixNano()
	got := formatUnixNano(ns)
	if got != "2026-06-03T08:00:00Z" {
		t.Fatalf("got %q want %q", got, "2026-06-03T08:00:00Z")
	}

	if formatUnixNano(0) != "" {
		t.Fatalf("zero should map to empty string")
	}
}
```

- [ ] **Step 2: Run, see it fail.**

```bash
GOCACHE=$(pwd)/.cache/go-build go test ./internal/mcpserver/ -run "TestParseRFC3339|TestFormatUnixNano" -v
```

Expected: FAIL with `undefined: parseRFC3339`.

- [ ] **Step 3: Implement `internal/mcpserver/timeconv.go`.**

```go
package mcpserver

import (
	"fmt"
	"time"
)

// parseRFC3339 returns the UnixNano value of s parsed as RFC 3339. Empty
// string returns an error so callers can distinguish "not set" from
// "explicit zero".
func parseRFC3339(s string) (int64, error) {
	if s == "" {
		return 0, fmt.Errorf("empty timestamp")
	}

	t, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		// Try plain RFC3339 (no fractional seconds).
		t, err = time.Parse(time.RFC3339, s)
		if err != nil {
			return 0, fmt.Errorf("parse timestamp %q: %w", s, err)
		}
	}

	return t.UnixNano(), nil
}

// formatUnixNano renders ns as an RFC 3339 UTC string. The zero value
// renders to "" so callers can detect unset fields. Nanos with trailing
// zeros are trimmed by time.Format.
func formatUnixNano(ns int64) string {
	if ns == 0 {
		return ""
	}
	return time.Unix(0, ns).UTC().Format(time.RFC3339Nano)
}
```

- [ ] **Step 4: Run, see it pass.**

```bash
GOCACHE=$(pwd)/.cache/go-build go test ./internal/mcpserver/ -run "TestParseRFC3339|TestFormatUnixNano" -v
```

Expected: PASS.

- [ ] **Step 5: Commit.**

```bash
git add internal/mcpserver/timeconv.go internal/mcpserver/timeconv_test.go
git commit -m "feat(mcp): RFC3339 / UnixNano conversion helpers"
```

---

## Task 8: Bearer-token validation with JWKS cache (TDD)

**Files:**
- Create: `internal/mcpserver/auth.go`
- Create: `internal/mcpserver/auth_test.go`

The auth middleware validates incoming `Authorization: Bearer <jwt>`, verifying signature against a JWKS fetched from the AS (and cached in memory), and checking `iss`, `aud`, `exp`, and scope.

This is the highest-stakes piece of the MCP server. TDD with a stand-in `httptest.Server` serving JWKS.

- [ ] **Step 1: Write the failing test.**

```go
package mcpserver

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"git.sr.ht/~mr_mattr/slowmonster/internal/auth"
)

// jwksTestServer spins up an httptest.Server that publishes a JWKS for the
// given public key. Returns the server URL.
func jwksTestServer(t *testing.T, pub *ecdsa.PublicKey) *httptest.Server {
	t.Helper()

	body, _, err := auth.JWKS(pub)
	if err != nil {
		t.Fatalf("auth.JWKS: %v", err)
	}

	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(body)
	}))
}

// mintFor returns a freshly signed token for the given audience/scope.
func mintFor(t *testing.T, privPath string, iss, aud, scope string) string {
	t.Helper()
	tok, err := auth.MintOAuthAccess(t.Context(), auth.OAuthAccessInput{
		UserID:         uuid.New(),
		Issuer:         iss,
		Audience:       aud,
		Scope:          scope,
		Lifetime:       time.Hour,
		PrivateKeyFile: privPath,
	})
	if err != nil {
		t.Fatalf("MintOAuthAccess: %v", err)
	}
	return tok
}

func writePKCS8(t *testing.T, priv *ecdsa.PrivateKey) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "private.pem")
	bytes, err := x509.MarshalPKCS8PrivateKey(priv)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	pemBytes := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: bytes})
	if err := os.WriteFile(path, pemBytes, 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}
	return path
}

func TestValidator_GoldenPath(t *testing.T) {
	t.Parallel()

	priv, err := ecdsa.GenerateKey(elliptic.P521(), rand.Reader)
	if err != nil {
		t.Fatalf("genkey: %v", err)
	}
	jwks := jwksTestServer(t, &priv.PublicKey)
	defer jwks.Close()

	privPath := writePKCS8(t, priv)

	v := NewValidator(ValidatorConfig{
		ExpectedIssuer:   "https://as.test/",
		ExpectedAudience: "https://mcp.test/",
		JWKSURL:          jwks.URL,
	})

	tok := mintFor(t, privPath, "https://as.test/", "https://mcp.test/", "slowmo.read slowmo.write")

	claims, err := v.Validate(t.Context(), tok)
	if err != nil {
		t.Fatalf("Validate: %v", err)
	}
	if claims.UserID == uuid.Nil {
		t.Fatalf("UserID empty")
	}
	if !claims.HasScope("slowmo.read") {
		t.Fatalf("missing scope slowmo.read")
	}
	if !claims.HasScope("slowmo.write") {
		t.Fatalf("missing scope slowmo.write")
	}
	if claims.HasScope("billing.write") {
		t.Fatalf("unexpected scope billing.write")
	}
}

func TestValidator_WrongAudience(t *testing.T) {
	t.Parallel()

	priv, _ := ecdsa.GenerateKey(elliptic.P521(), rand.Reader)
	jwks := jwksTestServer(t, &priv.PublicKey)
	defer jwks.Close()

	privPath := writePKCS8(t, priv)

	v := NewValidator(ValidatorConfig{
		ExpectedIssuer:   "https://as.test/",
		ExpectedAudience: "https://mcp.test/",
		JWKSURL:          jwks.URL,
	})

	tok := mintFor(t, privPath, "https://as.test/", "https://other.test/", "slowmo.read")

	_, err := v.Validate(t.Context(), tok)
	if err == nil || !strings.Contains(err.Error(), "audience") {
		t.Fatalf("expected audience error, got %v", err)
	}
}

func TestValidator_WrongSigner(t *testing.T) {
	t.Parallel()

	// JWKS serves keyA; the token is signed by keyB. Validation must fail.
	keyA, _ := ecdsa.GenerateKey(elliptic.P521(), rand.Reader)
	keyB, _ := ecdsa.GenerateKey(elliptic.P521(), rand.Reader)

	jwks := jwksTestServer(t, &keyA.PublicKey)
	defer jwks.Close()

	privPath := writePKCS8(t, keyB)

	v := NewValidator(ValidatorConfig{
		ExpectedIssuer:   "https://as.test/",
		ExpectedAudience: "https://mcp.test/",
		JWKSURL:          jwks.URL,
	})

	tok := mintFor(t, privPath, "https://as.test/", "https://mcp.test/", "slowmo.read")

	if _, err := v.Validate(t.Context(), tok); err == nil {
		t.Fatalf("validation must fail when signer key is not in JWKS")
	}
}
```

- [ ] **Step 2: Run, see it fail.**

```bash
GOCACHE=$(pwd)/.cache/go-build go test ./internal/mcpserver/ -run TestValidator -v
```

Expected: FAIL with `undefined: NewValidator` / `undefined: ValidatorConfig`.

- [ ] **Step 3: Implement `internal/mcpserver/auth.go`.**

```go
package mcpserver

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"strings"
	"sync"
	"time"

	jwt "github.com/dgrijalva/jwt-go"
	"github.com/google/uuid"
)

// ValidatorConfig holds the static settings for token validation.
type ValidatorConfig struct {
	ExpectedIssuer   string
	ExpectedAudience string
	JWKSURL          string
	// JWKSRefresh controls how long a cached JWKS is reused before re-fetch.
	JWKSRefresh time.Duration
	// HTTPClient defaults to http.DefaultClient if nil.
	HTTPClient *http.Client
}

// Validator validates incoming bearer tokens.
type Validator struct {
	cfg ValidatorConfig

	mu       sync.RWMutex
	keys     map[string]*ecdsa.PublicKey
	fetchedAt time.Time
}

// NewValidator returns a Validator. JWKSRefresh defaults to 1 hour.
func NewValidator(cfg ValidatorConfig) *Validator {
	if cfg.JWKSRefresh <= 0 {
		cfg.JWKSRefresh = time.Hour
	}
	if cfg.HTTPClient == nil {
		cfg.HTTPClient = http.DefaultClient
	}
	return &Validator{cfg: cfg, keys: make(map[string]*ecdsa.PublicKey)}
}

// Claims is the validated subset of the JWT.
type Claims struct {
	UserID uuid.UUID
	Scope  string
}

// HasScope reports whether the token carries the given scope.
func (c Claims) HasScope(s string) bool {
	for _, t := range strings.Fields(c.Scope) {
		if t == s {
			return true
		}
	}
	return false
}

// Validate verifies signature + iss/aud/exp and returns the parsed Claims.
func (v *Validator) Validate(ctx context.Context, tokenStr string) (Claims, error) {
	tok, err := jwt.Parse(tokenStr, func(t *jwt.Token) (interface{}, error) {
		kid, _ := t.Header["kid"].(string)
		return v.keyForKid(ctx, kid)
	})
	if err != nil {
		return Claims{}, fmt.Errorf("parse token: %w", err)
	}

	claims, ok := tok.Claims.(jwt.MapClaims)
	if !ok || !tok.Valid {
		return Claims{}, fmt.Errorf("invalid claims")
	}

	if iss, _ := claims["iss"].(string); iss != v.cfg.ExpectedIssuer {
		return Claims{}, fmt.Errorf("issuer mismatch: %q", iss)
	}
	if aud, _ := claims["aud"].(string); aud != v.cfg.ExpectedAudience {
		return Claims{}, fmt.Errorf("audience mismatch: %q", aud)
	}

	userIDStr, _ := claims["user_id"].(string)
	uid, err := uuid.Parse(userIDStr)
	if err != nil {
		return Claims{}, fmt.Errorf("user_id parse: %w", err)
	}

	scope, _ := claims["scope"].(string)
	return Claims{UserID: uid, Scope: scope}, nil
}

func (v *Validator) keyForKid(ctx context.Context, kid string) (*ecdsa.PublicKey, error) {
	v.mu.RLock()
	if time.Since(v.fetchedAt) < v.cfg.JWKSRefresh {
		if k, ok := v.keys[kid]; ok {
			v.mu.RUnlock()
			return k, nil
		}
	}
	v.mu.RUnlock()

	if err := v.refreshJWKS(ctx); err != nil {
		return nil, err
	}

	v.mu.RLock()
	defer v.mu.RUnlock()
	if k, ok := v.keys[kid]; ok {
		return k, nil
	}
	// If kid is empty, return any single key (legacy compatibility).
	if kid == "" && len(v.keys) == 1 {
		for _, k := range v.keys {
			return k, nil
		}
	}
	return nil, fmt.Errorf("kid %q not in JWKS", kid)
}

type jwkRaw struct {
	Kty string `json:"kty"`
	Crv string `json:"crv"`
	Kid string `json:"kid"`
	X   string `json:"x"`
	Y   string `json:"y"`
}

type jwksRaw struct {
	Keys []jwkRaw `json:"keys"`
}

func (v *Validator) refreshJWKS(ctx context.Context) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, v.cfg.JWKSURL, nil)
	if err != nil {
		return fmt.Errorf("jwks request: %w", err)
	}
	resp, err := v.cfg.HTTPClient.Do(req)
	if err != nil {
		return fmt.Errorf("jwks fetch: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("jwks read: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("jwks status %d: %s", resp.StatusCode, body)
	}

	var raw jwksRaw
	if err := json.Unmarshal(body, &raw); err != nil {
		return fmt.Errorf("jwks decode: %w", err)
	}

	next := make(map[string]*ecdsa.PublicKey, len(raw.Keys))
	for _, k := range raw.Keys {
		if k.Kty != "EC" || k.Crv != "P-521" {
			continue
		}
		xb, err := base64.RawURLEncoding.DecodeString(k.X)
		if err != nil {
			return fmt.Errorf("jwks x decode: %w", err)
		}
		yb, err := base64.RawURLEncoding.DecodeString(k.Y)
		if err != nil {
			return fmt.Errorf("jwks y decode: %w", err)
		}
		next[k.Kid] = &ecdsa.PublicKey{
			Curve: elliptic.P521(),
			X:     new(big.Int).SetBytes(xb),
			Y:     new(big.Int).SetBytes(yb),
		}
	}

	v.mu.Lock()
	v.keys = next
	v.fetchedAt = time.Now()
	v.mu.Unlock()
	return nil
}
```

- [ ] **Step 4: Run, see it pass.**

```bash
GOCACHE=$(pwd)/.cache/go-build go test ./internal/mcpserver/ -run TestValidator -v
```

Expected: 3 PASS.

- [ ] **Step 5: Commit.**

```bash
git add internal/mcpserver/auth.go internal/mcpserver/auth_test.go
git commit -m "feat(mcp): OAuth bearer validation with cached JWKS"
```

---

## Task 9: Protected Resource metadata handler

**Files:**
- Create: `internal/mcpserver/resource_meta.go`

`/.well-known/oauth-protected-resource` (RFC 9728). Static JSON keyed off Config.

- [ ] **Step 1: Create the file.**

```go
package mcpserver

import (
	"encoding/json"
	"log/slog"
	"net/http"
)

type protectedResourceMetadata struct {
	Resource               string   `json:"resource"`
	AuthorizationServers   []string `json:"authorization_servers"`
	ScopesSupported        []string `json:"scopes_supported"`
	BearerMethodsSupported []string `json:"bearer_methods_supported"`
}

// resourceMetaHandler serves the RFC 9728 metadata document.
func resourceMetaHandler(cfg Config) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		doc := protectedResourceMetadata{
			Resource:               cfg.PublicURL,
			AuthorizationServers:   []string{cfg.ASIssuer},
			ScopesSupported:        cfg.ScopesSupported,
			BearerMethodsSupported: []string{"header"},
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "public, max-age=300")
		if err := json.NewEncoder(w).Encode(doc); err != nil {
			slog.ErrorContext(r.Context(), "resource meta encode", "error", err)
		}
	}
}
```

- [ ] **Step 2: Build.**

```bash
GOCACHE=$(pwd)/.cache/go-build go build ./internal/mcpserver/
```

Expected: clean.

- [ ] **Step 3: Commit.**

```bash
git add internal/mcpserver/resource_meta.go
git commit -m "feat(mcp): /.well-known/oauth-protected-resource handler"
```

---

## Task 10: Server assembly — HTTP + MCP transport + auth middleware + per-request session

**Files:**
- Create: `internal/mcpserver/server.go`
- Modify: `cmd/mcp/main.go`

The server holds: a long-lived gRPC `ClientConn`, a `Validator`, an `mcp.Server` with tools registered, and an `http.Server`. Per-request: auth middleware extracts the bearer, runs `Validator.Validate`, stashes Claims and a `*client.Session` on the request context. Tools pull them off the context.

- [ ] **Step 1: Create `internal/mcpserver/server.go`.**

```go
package mcpserver

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/credentials/insecure"

	"git.sr.ht/~mr_mattr/slowmonster/slowmo/client"
)

// ctxKey is the unexported type used for request-context keys.
type ctxKey struct{ name string }

var (
	claimsKey  = ctxKey{"mcpclaims"}
	sessionKey = ctxKey{"mcpsession"}
)

// Server bundles the long-lived state.
type Server struct {
	cfg       Config
	validator *Validator
	mcpSrv    *mcp.Server
	grpcConn  *grpc.ClientConn
	httpSrv   *http.Server
}

// New constructs a Server; caller must call Start and Stop.
func New(cfg Config) (*Server, error) {
	conn, err := dialGRPC(cfg)
	if err != nil {
		return nil, fmt.Errorf("dial grpc: %w", err)
	}

	v := NewValidator(ValidatorConfig{
		ExpectedIssuer:   cfg.ASIssuer,
		ExpectedAudience: cfg.PublicURL,
		JWKSURL:          cfg.JWKSURL,
	})

	mcpSrv := mcp.NewServer(&mcp.Implementation{
		Name:    "slowmonster",
		Version: "v0.1.0",
	}, nil)

	s := &Server{
		cfg:       cfg,
		validator: v,
		mcpSrv:    mcpSrv,
		grpcConn:  conn,
	}

	RegisterAll(mcpSrv, s.sessionFromContext)

	mux := http.NewServeMux()
	mux.Handle("GET /.well-known/oauth-protected-resource", resourceMetaHandler(cfg))
	mux.Handle("/mcp", s.authMiddleware(s.mcpHandler()))

	s.httpSrv = &http.Server{
		Addr:              cfg.Listen,
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
	}

	return s, nil
}

// Start blocks until the server stops.
func (s *Server) Start(ctx context.Context) error {
	slog.InfoContext(ctx, "mcp server listening", "addr", s.cfg.Listen)
	if s.cfg.TLSCert != "" && s.cfg.TLSKey != "" {
		err := s.httpSrv.ListenAndServeTLS(s.cfg.TLSCert, s.cfg.TLSKey)
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			return fmt.Errorf("https serve: %w", err)
		}
		return nil
	}
	err := s.httpSrv.ListenAndServe()
	if err != nil && !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("http serve: %w", err)
	}
	return nil
}

// Stop performs graceful shutdown.
func (s *Server) Stop(ctx context.Context) error {
	shutdownCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := s.httpSrv.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("http shutdown: %w", err)
	}
	if err := s.grpcConn.Close(); err != nil {
		return fmt.Errorf("grpc close: %w", err)
	}
	return nil
}

func dialGRPC(cfg Config) (*grpc.ClientConn, error) {
	target := fmt.Sprintf("%s:%d", cfg.GRPCHost, cfg.GRPCPort)
	var opts []grpc.DialOption
	if cfg.GRPCSkipTLS {
		opts = append(opts, grpc.WithTransportCredentials(insecure.NewCredentials()))
	} else {
		opts = append(opts, grpc.WithTransportCredentials(credentials.NewTLS(&tls.Config{})))
	}
	return grpc.NewClient(target, opts...)
}

// authMiddleware extracts and validates the bearer; rejects with proper
// WWW-Authenticate header on failure so MCP clients can discover the AS.
func (s *Server) authMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw := r.Header.Get("Authorization")
		if !strings.HasPrefix(raw, "Bearer ") {
			s.unauthorized(w)
			return
		}
		tok := strings.TrimPrefix(raw, "Bearer ")

		claims, err := s.validator.Validate(r.Context(), tok)
		if err != nil {
			slog.WarnContext(r.Context(), "bearer validation failed", "error", err)
			s.unauthorized(w)
			return
		}

		// Build a per-request session that forwards the bearer to gRPC.
		sess := &client.Session{
			Conn: s.grpcConn,
			TokenProvider: func() (string, error) { return tok, nil },
		}
		// Wire the gRPC sub-clients on the new Session.
		client.AttachClients(sess, s.grpcConn) // helper introduced in Task 11

		ctx := context.WithValue(r.Context(), claimsKey, claims)
		ctx = context.WithValue(ctx, sessionKey, sess)

		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func (s *Server) unauthorized(w http.ResponseWriter) {
	w.Header().Set("WWW-Authenticate", fmt.Sprintf(
		`Bearer realm="slowmonster-mcp", error="invalid_token", resource_metadata=%q`,
		strings.TrimRight(s.cfg.PublicURL, "/")+"/.well-known/oauth-protected-resource",
	))
	http.Error(w, "unauthorized", http.StatusUnauthorized)
}

func (s *Server) mcpHandler() http.Handler {
	return mcp.NewStreamableHTTPHandler(func(_ *http.Request) *mcp.Server {
		return s.mcpSrv
	}, nil)
}

// sessionFromContext is the function tools call to grab the per-request session.
func (s *Server) sessionFromContext(ctx context.Context) (*client.Session, error) {
	sess, ok := ctx.Value(sessionKey).(*client.Session)
	if !ok || sess == nil {
		return nil, fmt.Errorf("no session on context (unauthenticated?)")
	}
	return sess, nil
}

// claimsFromContext returns the validated Claims on the request context.
func claimsFromContext(ctx context.Context) (Claims, bool) {
	c, ok := ctx.Value(claimsKey).(Claims)
	return c, ok
}

```

(`requireScope` is defined in Task 12 (`tickets.go`) alongside the first tools that use it. The `client.AttachClients` reference is finalized in Step 2 below. To keep this step's commit buildable, we delay the `RegisterAll(...)` call to Task 15 — see Step 4.)

- [ ] **Step 2: Add `client.AttachClients` to `slowmo/client/session.go`.**

The MCP server needs to set up sub-clients on a Session that was constructed by hand (not via `NewSession`, which dials). Add a small helper:

```go
// AttachClients wires the gRPC sub-clients on a Session whose Conn is
// already set (e.g., when the session is constructed by hand in the MCP server).
func AttachClients(s *Session, conn *grpc.ClientConn) {
	s.tickets = api.NewTicketServClient(conn)
	s.times = api.NewTimeServClient(conn)
	s.amounts = api.NewAmountServClient(conn)
	s.reports = api.NewReportServClient(conn)
	s.invoices = api.NewInvoiceServClient(conn)
	s.users = api.NewUserServClient(conn)
	s.sessions = api.NewSessionServClient(conn)
	s.authsvc = api.NewAuthServClient(conn)
}
```

Place it right after `NewSession`.

- [ ] **Step 3: Wire it all in `cmd/mcp/main.go`.**

Replace the stub from Task 5 with:

```go
package main

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"git.sr.ht/~mr_mattr/slowmonster/internal/logging"
	"git.sr.ht/~mr_mattr/slowmonster/internal/mcpserver"
)

func main() {
	slog.SetDefault(slog.New(logging.NewContextHandler(slog.NewTextHandler(os.Stdout, nil))))

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	cfg, err := mcpserver.Load()
	if err != nil {
		slog.ErrorContext(ctx, "config load", "error", err)
		os.Exit(1)
	}

	srv, err := mcpserver.New(cfg)
	if err != nil {
		slog.ErrorContext(ctx, "server init", "error", err)
		os.Exit(1)
	}

	errCh := make(chan error, 1)
	go func() { errCh <- srv.Start(ctx) }()

	select {
	case <-ctx.Done():
		slog.InfoContext(ctx, "shutdown signal received")
	case err := <-errCh:
		if err != nil {
			slog.ErrorContext(ctx, "server exited with error", "error", err)
		}
	}

	if err := srv.Stop(context.Background()); err != nil && !errors.Is(err, context.Canceled) {
		slog.ErrorContext(ctx, "shutdown error", "error", err)
	}
}
```

- [ ] **Step 4: Don't build yet — `RegisterAll` doesn't exist until Task 14 and `requireScope` is a placeholder. Commit anyway to mark the scaffolding milestone — the build will be red between Tasks 10 and 14.**

Actually, to keep each commit buildable, comment out the `RegisterAll(mcpSrv, ...)` call and the `requireScope` helper in `server.go` for now, leaving a TODO marker. That way each task's commit builds clean.

Replace `RegisterAll(mcpSrv, s.sessionFromContext)` with:

```go
	// Tools registered in Task 14 — RegisterAll(mcpSrv, s.sessionFromContext)
```

And delete the placeholder `requireScope` helper from `server.go` entirely (each tool will inline its scope check, per Task 11 onwards).

- [ ] **Step 5: Build.**

```bash
GOCACHE=$(pwd)/.cache/go-build go build ./...
```

Expected: clean.

- [ ] **Step 6: Commit.**

```bash
git add internal/mcpserver/server.go slowmo/client/session.go cmd/mcp/main.go
git commit -m "feat(mcp): server assembly with auth middleware and per-request session"
```

---

## Task 11: `get_current_user` tool

**Files:**
- Create: `internal/mcpserver/user.go`

First tool. Establishes the registration pattern subsequent tasks reuse. Returns the user's id, username, and timezone.

- [ ] **Step 1: Create the file.**

```go
package mcpserver

import (
	"context"
	"fmt"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"git.sr.ht/~mr_mattr/slowmonster/slowmo/client"
)

// GetCurrentUserInput is empty — the tool takes no parameters.
type GetCurrentUserInput struct{}

// GetCurrentUserOutput is what the AI client receives.
type GetCurrentUserOutput struct {
	UserID   string `json:"user_id"   jsonschema:"the authenticated user's UUID"`
	Username string `json:"username"  jsonschema:"the authenticated user's username"`
	Timezone string `json:"timezone"  jsonschema:"IANA timezone, empty if not set"`
}

// registerUserTools registers get_current_user.
func registerUserTools(s *mcp.Server, getSession func(ctx context.Context) (*client.Session, error)) {
	mcp.AddTool(s, &mcp.Tool{
		Name:        "get_current_user",
		Description: "Return the authenticated user's UUID, username, and timezone. Call this once at session start to resolve relative times like '8 this morning' against the user's TZ.",
		Annotations: &mcp.ToolAnnotations{ReadOnly: true},
	}, func(ctx context.Context, _ *mcp.CallToolRequest, _ GetCurrentUserInput) (*mcp.CallToolResult, GetCurrentUserOutput, error) {
		claims, ok := claimsFromContext(ctx)
		if !ok {
			return nil, GetCurrentUserOutput{}, &Error{Code: "unauthenticated", Message: "no claims"}
		}
		if !claims.HasScope("slowmo.read") {
			return nil, GetCurrentUserOutput{}, &Error{Code: "permission_denied", Message: "scope slowmo.read required"}
		}

		sess, err := getSession(ctx)
		if err != nil {
			return nil, GetCurrentUserOutput{}, &Error{Code: "internal", Message: err.Error()}
		}

		u, err := sess.GetCurrentUser(ctx)
		if err != nil {
			return nil, GetCurrentUserOutput{}, GRPCStatusToMCPError(err)
		}

		out := GetCurrentUserOutput{
			UserID:   u.Id,
			Username: u.Username,
			Timezone: u.Timezone,
		}
		return &mcp.CallToolResult{
			Content: []mcp.Content{
				&mcp.TextContent{Text: fmt.Sprintf("Authenticated as %s (timezone: %s)", u.Username, u.Timezone)},
			},
		}, out, nil
	})
}
```

- [ ] **Step 2: Build.**

```bash
GOCACHE=$(pwd)/.cache/go-build go build ./internal/mcpserver/
```

Expected: clean.

- [ ] **Step 3: Commit.**

```bash
git add internal/mcpserver/user.go
git commit -m "feat(mcp): get_current_user tool"
```

---

## Task 12: Ticket tools (9 tools)

**Files:**
- Create: `internal/mcpserver/tickets.go`
- Modify: `slowmo/client/tickets.go` — add `GetTickets(ctx)` overload that respects context (the existing one ignores ctx); leave the original for back-compat or update both call sites.

Inspect first: `slowmo/client/tickets.go` `GetTickets` currently does `context.Background()` internally. We need a ctx-aware variant.

- [ ] **Step 1: Add `GetTicketsCtx` to `slowmo/client/tickets.go`.**

After the existing `GetTickets` method, add:

```go
// GetTicketsCtx is GetTickets but honors the caller's context.
func (s *Session) GetTicketsCtx(ctx context.Context) ([]*api.Ticket, error) {
	stream, err := s.tickets.GetTickets(ctx, &api.TicketQuery{})
	if err != nil {
		return nil, fmt.Errorf("there was an error connecting to the tickets API: %w", err)
	}
	return collectStream(stream)
}
```

Existing `GetTickets()` (no-ctx) stays unchanged so the slowmo CLI keeps working.

- [ ] **Step 2: Build to confirm the helper compiles.**

```bash
GOCACHE=$(pwd)/.cache/go-build go build ./slowmo/client/
```

- [ ] **Step 3: Create `internal/mcpserver/tickets.go`.**

```go
package mcpserver

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"git.sr.ht/~mr_mattr/slowmonster/api"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/client"
)

// TicketDTO is the MCP-side shape of a ticket — same fields as api.Ticket
// but with timestamps as RFC3339 strings.
type TicketDTO struct {
	ID                string  `json:"id"`
	Description       string  `json:"description"`
	ClosedAt          string  `json:"closed_at,omitempty"`
	DaysInWeek        float64 `json:"days_in_week"`
	Priority          *int64  `json:"priority,omitempty"`
	ParentID          string  `json:"parent_id,omitempty"`
	StartTime         string  `json:"start_time,omitempty"`
	DueDate           string  `json:"due_date,omitempty"`
	Notes             string  `json:"notes"`
	CreatedAt         string  `json:"created_at"`
	UpdatedAt         string  `json:"updated_at"`
	Order             *float64 `json:"order,omitempty"`
	CompletedAt       string  `json:"completed_at,omitempty"`
	RecurrenceCount   *int64  `json:"recurrence_count,omitempty"`
	RecurrenceUnit    string  `json:"recurrence_unit,omitempty"`
	StartTimeAnchor   string  `json:"start_time_anchor,omitempty"`
	DueDateAnchor     string  `json:"due_date_anchor,omitempty"`
}

func ticketToDTO(t *api.Ticket) TicketDTO {
	d := TicketDTO{
		ID:          t.Id,
		Description: t.Description,
		DaysInWeek:  t.DaysInWeek,
		ParentID:    derefStringPtr(t.ParentId),
		Notes:       t.Notes,
		CreatedAt:   formatUnixNano(t.CreatedAt),
		UpdatedAt:   formatUnixNano(t.UpdatedAt),
		ClosedAt:    formatUnixNano(derefInt64(t.ClosedAt)),
		StartTime:   formatUnixNano(derefInt64(t.StartTime)),
		DueDate:     formatUnixNano(derefInt64(t.DueDate)),
		CompletedAt: formatUnixNano(derefInt64(t.CompletedAt)),
		RecurrenceUnit: derefStringPtr(t.RecurrenceUnit),
		StartTimeAnchor: formatUnixNano(derefInt64(t.StartTimeAnchor)),
		DueDateAnchor:   formatUnixNano(derefInt64(t.DueDateAnchor)),
	}
	if t.Priority != nil {
		v := *t.Priority
		d.Priority = &v
	}
	if t.Order != nil {
		v := *t.Order
		d.Order = &v
	}
	if t.RecurrenceCount != nil {
		v := *t.RecurrenceCount
		d.RecurrenceCount = &v
	}
	return d
}

func derefStringPtr(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}
func derefInt64(p *int64) int64 {
	if p == nil {
		return 0
	}
	return *p
}

// ---- list_tickets ----

type ListTicketsInput struct {
	IncludeCompleted bool `json:"include_completed,omitempty" jsonschema:"include completed tickets"`
	IncludeClosed    bool `json:"include_closed,omitempty"    jsonschema:"include closed tickets"`
}
type ListTicketsOutput struct {
	Tickets []TicketDTO `json:"tickets"`
}

// ---- find_tickets ----

type FindTicketsInput struct {
	Query string `json:"query" jsonschema:"case-insensitive substring to search in description and notes"`
	Limit int    `json:"limit,omitempty" jsonschema:"max results (default 10)"`
}
type FindTicketsOutput struct {
	Tickets []TicketDTO `json:"tickets"`
}

// ---- get_ticket ----

type GetTicketInput struct {
	ID string `json:"id" jsonschema:"ticket UUID"`
}
type GetTicketOutput struct {
	Ticket TicketDTO `json:"ticket"`
}

// ---- create_ticket ----

type CreateTicketInput struct {
	Description     string  `json:"description"`
	ParentID        string  `json:"parent_id,omitempty"`
	Priority        *int64  `json:"priority,omitempty"`
	DaysInWeek      float64 `json:"days_in_week,omitempty"`
	StartTime       string  `json:"start_time,omitempty"`
	DueDate         string  `json:"due_date,omitempty"`
	Notes           string  `json:"notes,omitempty"`
	RecurrenceCount *int64  `json:"recurrence_count,omitempty"`
	RecurrenceUnit  string  `json:"recurrence_unit,omitempty"`
	StartTimeAnchor string  `json:"start_time_anchor,omitempty"`
	DueDateAnchor   string  `json:"due_date_anchor,omitempty"`
}
type CreateTicketOutput struct {
	Ticket TicketDTO `json:"ticket"`
}

// ---- update_ticket ----

type UpdateTicketInput struct {
	ID              string   `json:"id"`
	Description     *string  `json:"description,omitempty"`
	ParentID        *string  `json:"parent_id,omitempty"`
	Priority        *int64   `json:"priority,omitempty"`
	DaysInWeek      *float64 `json:"days_in_week,omitempty"`
	StartTime       *string  `json:"start_time,omitempty"`
	DueDate         *string  `json:"due_date,omitempty"`
	Notes           *string  `json:"notes,omitempty"`
	RecurrenceCount *int64   `json:"recurrence_count,omitempty"`
	RecurrenceUnit  *string  `json:"recurrence_unit,omitempty"`
}
type UpdateTicketOutput struct {
	Ticket TicketDTO `json:"ticket"`
}

// ---- close_ticket, complete_ticket ----

type SimpleTicketIDInput struct {
	ID string `json:"id"`
}

// ---- reorder_tickets ----

type ReorderTicketsInput struct {
	Orders []struct {
		TicketID string `json:"ticket_id"`
		Priority int64  `json:"priority"`
		Order    int64  `json:"order"`
	} `json:"orders"`
	ClearIDs []string `json:"clear_ids,omitempty"`
}
type ReorderTicketsOutput struct {
	OK bool `json:"ok"`
}

// ---- delete_ticket ----

type DeleteTicketInput struct {
	ID string `json:"id"`
}
type DeleteTicketOutput struct {
	OK bool `json:"ok"`
}

// registerTicketTools registers all nine ticket tools.
func registerTicketTools(s *mcp.Server, getSession func(ctx context.Context) (*client.Session, error)) {
	// list_tickets
	mcp.AddTool(s, &mcp.Tool{
		Name:        "list_tickets",
		Description: "List all tickets for the authenticated user. By default returns only open + uncompleted tickets.",
		Annotations: &mcp.ToolAnnotations{ReadOnly: true},
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in ListTicketsInput) (*mcp.CallToolResult, ListTicketsOutput, error) {
		if err := requireScope(ctx, "slowmo.read"); err != nil {
			return nil, ListTicketsOutput{}, err
		}
		sess, err := getSession(ctx)
		if err != nil {
			return nil, ListTicketsOutput{}, internalErr(err)
		}
		tickets, err := sess.GetTicketsCtx(ctx)
		if err != nil {
			return nil, ListTicketsOutput{}, GRPCStatusToMCPError(err)
		}
		out := ListTicketsOutput{Tickets: filterTickets(tickets, in.IncludeCompleted, in.IncludeClosed)}
		return summaryResult(fmt.Sprintf("%d tickets", len(out.Tickets))), out, nil
	})

	// find_tickets
	mcp.AddTool(s, &mcp.Tool{
		Name:        "find_tickets",
		Description: "Case-insensitive substring match against ticket description + notes. Returns up to `limit` matches (default 10).",
		Annotations: &mcp.ToolAnnotations{ReadOnly: true},
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in FindTicketsInput) (*mcp.CallToolResult, FindTicketsOutput, error) {
		if err := requireScope(ctx, "slowmo.read"); err != nil {
			return nil, FindTicketsOutput{}, err
		}
		if in.Limit <= 0 {
			in.Limit = 10
		}
		sess, err := getSession(ctx)
		if err != nil {
			return nil, FindTicketsOutput{}, internalErr(err)
		}
		all, err := sess.GetTicketsCtx(ctx)
		if err != nil {
			return nil, FindTicketsOutput{}, GRPCStatusToMCPError(err)
		}
		q := strings.ToLower(in.Query)
		out := FindTicketsOutput{}
		for _, t := range all {
			if strings.Contains(strings.ToLower(t.Description), q) || strings.Contains(strings.ToLower(t.Notes), q) {
				out.Tickets = append(out.Tickets, ticketToDTO(t))
				if len(out.Tickets) >= in.Limit {
					break
				}
			}
		}
		return summaryResult(fmt.Sprintf("%d matches", len(out.Tickets))), out, nil
	})

	// get_ticket
	mcp.AddTool(s, &mcp.Tool{
		Name:        "get_ticket",
		Description: "Return a single ticket by UUID.",
		Annotations: &mcp.ToolAnnotations{ReadOnly: true},
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in GetTicketInput) (*mcp.CallToolResult, GetTicketOutput, error) {
		if err := requireScope(ctx, "slowmo.read"); err != nil {
			return nil, GetTicketOutput{}, err
		}
		sess, err := getSession(ctx)
		if err != nil {
			return nil, GetTicketOutput{}, internalErr(err)
		}
		all, err := sess.GetTicketsCtx(ctx)
		if err != nil {
			return nil, GetTicketOutput{}, GRPCStatusToMCPError(err)
		}
		for _, t := range all {
			if t.Id == in.ID {
				return summaryResult(t.Description), GetTicketOutput{Ticket: ticketToDTO(t)}, nil
			}
		}
		return nil, GetTicketOutput{}, &Error{Code: "not_found", Message: "no ticket with id " + in.ID}
	})

	// create_ticket
	mcp.AddTool(s, &mcp.Tool{
		Name:        "create_ticket",
		Description: "Create a new ticket. Returns the created Ticket including server-assigned id, created_at, updated_at.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in CreateTicketInput) (*mcp.CallToolResult, CreateTicketOutput, error) {
		if err := requireScope(ctx, "slowmo.write"); err != nil {
			return nil, CreateTicketOutput{}, err
		}
		sess, err := getSession(ctx)
		if err != nil {
			return nil, CreateTicketOutput{}, internalErr(err)
		}
		t, err := buildTicketForCreate(in)
		if err != nil {
			return nil, CreateTicketOutput{}, &Error{Code: "invalid_input", Message: err.Error()}
		}
		if err := sess.CreateTicket(t); err != nil {
			return nil, CreateTicketOutput{}, GRPCStatusToMCPError(err)
		}
		// Re-fetch to return the persisted row (CreateTicket returns nothing on the wrapper).
		all, err := sess.GetTicketsCtx(ctx)
		if err != nil {
			return nil, CreateTicketOutput{}, GRPCStatusToMCPError(err)
		}
		for _, x := range all {
			if x.Description == t.Description && x.ParentId == t.ParentId {
				return summaryResult("created " + x.Description), CreateTicketOutput{Ticket: ticketToDTO(x)}, nil
			}
		}
		return summaryResult("created"), CreateTicketOutput{Ticket: ticketToDTO(t)}, nil
	})

	// update_ticket
	mcp.AddTool(s, &mcp.Tool{
		Name:        "update_ticket",
		Description: "Partial update of a ticket. Fields not provided are left unchanged on the server.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in UpdateTicketInput) (*mcp.CallToolResult, UpdateTicketOutput, error) {
		if err := requireScope(ctx, "slowmo.write"); err != nil {
			return nil, UpdateTicketOutput{}, err
		}
		sess, err := getSession(ctx)
		if err != nil {
			return nil, UpdateTicketOutput{}, internalErr(err)
		}
		all, err := sess.GetTicketsCtx(ctx)
		if err != nil {
			return nil, UpdateTicketOutput{}, GRPCStatusToMCPError(err)
		}
		var existing *api.Ticket
		for _, t := range all {
			if t.Id == in.ID {
				existing = t
				break
			}
		}
		if existing == nil {
			return nil, UpdateTicketOutput{}, &Error{Code: "not_found", Message: in.ID}
		}
		if err := mergeTicketUpdate(existing, in); err != nil {
			return nil, UpdateTicketOutput{}, &Error{Code: "invalid_input", Message: err.Error()}
		}
		if err := sess.UpdateTicket(existing); err != nil {
			return nil, UpdateTicketOutput{}, GRPCStatusToMCPError(err)
		}
		return summaryResult("updated " + existing.Description), UpdateTicketOutput{Ticket: ticketToDTO(existing)}, nil
	})

	// close_ticket
	mcp.AddTool(s, &mcp.Tool{
		Name:        "close_ticket",
		Description: "Close a ticket by setting closed_at = now. Distinct from delete.",
		Annotations: &mcp.ToolAnnotations{Idempotent: true},
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in SimpleTicketIDInput) (*mcp.CallToolResult, CreateTicketOutput, error) {
		if err := requireScope(ctx, "slowmo.write"); err != nil {
			return nil, CreateTicketOutput{}, err
		}
		return setTicketTimestamp(ctx, getSession, in.ID, "closed")
	})

	// complete_ticket
	mcp.AddTool(s, &mcp.Tool{
		Name:        "complete_ticket",
		Description: "Mark a ticket completed by setting completed_at = now.",
		Annotations: &mcp.ToolAnnotations{Idempotent: true},
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in SimpleTicketIDInput) (*mcp.CallToolResult, CreateTicketOutput, error) {
		if err := requireScope(ctx, "slowmo.write"); err != nil {
			return nil, CreateTicketOutput{}, err
		}
		return setTicketTimestamp(ctx, getSession, in.ID, "completed")
	})

	// reorder_tickets
	mcp.AddTool(s, &mcp.Tool{
		Name:        "reorder_tickets",
		Description: "Set priority and ordering for a batch of tickets, optionally clearing priorities on others.",
		Annotations: &mcp.ToolAnnotations{Idempotent: true},
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in ReorderTicketsInput) (*mcp.CallToolResult, ReorderTicketsOutput, error) {
		if err := requireScope(ctx, "slowmo.write"); err != nil {
			return nil, ReorderTicketsOutput{}, err
		}
		sess, err := getSession(ctx)
		if err != nil {
			return nil, ReorderTicketsOutput{}, internalErr(err)
		}
		orders := make([]client.TicketOrder, len(in.Orders))
		for i, o := range in.Orders {
			orders[i] = client.TicketOrder{TicketID: o.TicketID, Priority: o.Priority, Order: o.Order}
		}
		if err := sess.ReorderTickets(orders, in.ClearIDs); err != nil {
			return nil, ReorderTicketsOutput{}, GRPCStatusToMCPError(err)
		}
		return summaryResult(fmt.Sprintf("reordered %d", len(orders))), ReorderTicketsOutput{OK: true}, nil
	})

	// delete_ticket
	mcp.AddTool(s, &mcp.Tool{
		Name:        "delete_ticket",
		Description: "Delete a ticket. NOTE: server-side handler is currently unimplemented; this tool will return 'unimplemented' until the upstream RPC lands.",
		Annotations: &mcp.ToolAnnotations{Destructive: true},
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in DeleteTicketInput) (*mcp.CallToolResult, DeleteTicketOutput, error) {
		if err := requireScope(ctx, "slowmo.write"); err != nil {
			return nil, DeleteTicketOutput{}, err
		}
		sess, err := getSession(ctx)
		if err != nil {
			return nil, DeleteTicketOutput{}, internalErr(err)
		}
		if err := sess.DeleteTicket(&api.Ticket{Id: in.ID}); err != nil {
			return nil, DeleteTicketOutput{}, GRPCStatusToMCPError(err)
		}
		// DeleteTicket currently returns nil even though server-side is unimplemented;
		// surface this honestly to the AI client.
		return nil, DeleteTicketOutput{}, &Error{Code: "unimplemented", Message: "TicketServ.DeleteTicket is not implemented in the slowmonster server"}
	})
}

func summaryResult(text string) *mcp.CallToolResult {
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: text}}}
}

func internalErr(err error) *Error {
	return &Error{Code: "internal", Message: err.Error()}
}

// requireScope checks that the request's Claims include the given scope.
func requireScope(ctx context.Context, scope string) error {
	claims, ok := claimsFromContext(ctx)
	if !ok {
		return &Error{Code: "unauthenticated", Message: "no claims on context"}
	}
	if !claims.HasScope(scope) {
		return &Error{Code: "permission_denied", Message: "scope " + scope + " required"}
	}
	return nil
}

func filterTickets(in []*api.Ticket, includeCompleted, includeClosed bool) []TicketDTO {
	out := make([]TicketDTO, 0, len(in))
	for _, t := range in {
		if !includeClosed && t.ClosedAt != nil && *t.ClosedAt != 0 {
			continue
		}
		if !includeCompleted && t.CompletedAt != nil && *t.CompletedAt != 0 {
			continue
		}
		out = append(out, ticketToDTO(t))
	}
	return out
}

func buildTicketForCreate(in CreateTicketInput) (*api.Ticket, error) {
	t := &api.Ticket{
		Description: in.Description,
		Notes:       in.Notes,
		DaysInWeek:  in.DaysInWeek,
		Priority:    in.Priority,
		RecurrenceCount: in.RecurrenceCount,
	}
	if in.ParentID != "" {
		p := in.ParentID
		t.ParentId = &p
	}
	if in.RecurrenceUnit != "" {
		r := in.RecurrenceUnit
		t.RecurrenceUnit = &r
	}
	for _, p := range []struct {
		s   string
		out **int64
	}{
		{in.StartTime, &t.StartTime},
		{in.DueDate, &t.DueDate},
		{in.StartTimeAnchor, &t.StartTimeAnchor},
		{in.DueDateAnchor, &t.DueDateAnchor},
	} {
		if p.s == "" {
			continue
		}
		ns, err := parseRFC3339(p.s)
		if err != nil {
			return nil, err
		}
		*p.out = &ns
	}
	return t, nil
}

func mergeTicketUpdate(existing *api.Ticket, in UpdateTicketInput) error {
	if in.Description != nil {
		existing.Description = *in.Description
	}
	if in.Notes != nil {
		existing.Notes = *in.Notes
	}
	if in.DaysInWeek != nil {
		existing.DaysInWeek = *in.DaysInWeek
	}
	if in.Priority != nil {
		existing.Priority = in.Priority
	}
	if in.ParentID != nil {
		v := *in.ParentID
		existing.ParentId = &v
	}
	if in.RecurrenceCount != nil {
		existing.RecurrenceCount = in.RecurrenceCount
	}
	if in.RecurrenceUnit != nil {
		v := *in.RecurrenceUnit
		existing.RecurrenceUnit = &v
	}
	for _, p := range []struct {
		s *string
		out **int64
	}{
		{in.StartTime, &existing.StartTime},
		{in.DueDate, &existing.DueDate},
	} {
		if p.s == nil {
			continue
		}
		if *p.s == "" {
			// Explicit empty string clears the timestamp.
			var z int64
			*p.out = &z
			continue
		}
		ns, err := parseRFC3339(*p.s)
		if err != nil {
			return err
		}
		*p.out = &ns
	}
	return nil
}

func setTicketTimestamp(ctx context.Context, getSession func(ctx context.Context) (*client.Session, error), id, field string) (*mcp.CallToolResult, CreateTicketOutput, error) {
	sess, err := getSession(ctx)
	if err != nil {
		return nil, CreateTicketOutput{}, internalErr(err)
	}
	all, err := sess.GetTicketsCtx(ctx)
	if err != nil {
		return nil, CreateTicketOutput{}, GRPCStatusToMCPError(err)
	}
	var existing *api.Ticket
	for _, t := range all {
		if t.Id == id {
			existing = t
			break
		}
	}
	if existing == nil {
		return nil, CreateTicketOutput{}, &Error{Code: "not_found", Message: id}
	}
	now := nowNano()
	switch field {
	case "closed":
		existing.ClosedAt = &now
	case "completed":
		existing.CompletedAt = &now
	default:
		return nil, CreateTicketOutput{}, &Error{Code: "internal", Message: "unknown field " + field}
	}
	if err := sess.UpdateTicket(existing); err != nil {
		return nil, CreateTicketOutput{}, GRPCStatusToMCPError(err)
	}
	return summaryResult(field + " " + existing.Description), CreateTicketOutput{Ticket: ticketToDTO(existing)}, nil
}

func nowNano() int64 { return timeNowNano() }

// timeNowNano is a var so tests can stub it.
var timeNowNano = func() int64 { return timeNow().UnixNano() }
var timeNow = time.Now
```

(Yes the file is long. Keep it as a single file; it's homogeneous in shape and easier to read top-to-bottom than split across N small files.)

- [ ] **Step 4: Build.**

```bash
GOCACHE=$(pwd)/.cache/go-build go build ./...
```

Expected: clean. If `client.AttachClients` reports symbol-already-defined or similar, double-check Task 10's helper landed correctly.

- [ ] **Step 5: Commit.**

```bash
git add internal/mcpserver/tickets.go slowmo/client/tickets.go
git commit -m "feat(mcp): 9 ticket tools (list/find/get/create/update/close/complete/reorder/delete)"
```

---

## Task 13: Time tools (5 tools)

**Files:**
- Create: `internal/mcpserver/times.go`
- Modify: `slowmo/client/times.go` — add `GetTimesCtx`, `CreateTimeCtx`, `UpdateTimeCtx`, `DeleteTimeCtx` variants (the existing ones use `context.Background()`).

Pattern mirrors tickets.go.

- [ ] **Step 1: Add ctx-aware wrappers to `slowmo/client/times.go`.**

After the existing methods, add four ctx-aware variants. Leave the originals (the slowmo CLI keeps calling them).

```go
// GetTimesCtx is GetTimes but honors the caller's context.
func (s *Session) GetTimesCtx(ctx context.Context, q *api.TimeQuery) ([]*api.Time, error) {
	stream, err := s.times.GetTimes(ctx, q)
	if err != nil {
		return nil, fmt.Errorf("there was an error connecting to the times API: %w", err)
	}
	return collectStream(stream)
}

// CreateTimeCtx is CreateTime but honors the caller's context.
func (s *Session) CreateTimeCtx(ctx context.Context, t *api.Time) error {
	_, err := s.times.CreateTime(ctx, t)
	if err != nil {
		return fmt.Errorf("failed to create time: %w", err)
	}
	return nil
}

// UpdateTimeCtx is UpdateTime but honors the caller's context.
func (s *Session) UpdateTimeCtx(ctx context.Context, t *api.Time) error {
	if _, err := s.times.UpdateTime(ctx, t); err != nil {
		return fmt.Errorf("failed to update time: %w", err)
	}
	return nil
}

// DeleteTimeCtx is DeleteTime but honors the caller's context.
func (s *Session) DeleteTimeCtx(ctx context.Context, t *api.Time) error {
	if _, err := s.times.DeleteTime(ctx, t); err != nil {
		return fmt.Errorf("failed to delete time: %w", err)
	}
	return nil
}
```

- [ ] **Step 2: Create `internal/mcpserver/times.go`.**

```go
package mcpserver

import (
	"context"
	"fmt"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"git.sr.ht/~mr_mattr/slowmonster/api"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/client"
)

type TimeDTO struct {
	ID          string `json:"id"`
	TicketID    string `json:"ticket_id"`
	Description string `json:"description"`
	StartedAt   string `json:"started_at"`
	EndedAt     string `json:"ended_at,omitempty"`
	CreatedAt   string `json:"created_at"`
	UpdatedAt   string `json:"updated_at"`
}

func timeToDTO(t *api.Time) TimeDTO {
	return TimeDTO{
		ID: t.Id, TicketID: t.TicketId, Description: t.Description,
		StartedAt: formatUnixNano(t.StartedAt),
		EndedAt:   formatUnixNano(t.EndedAt),
		CreatedAt: formatUnixNano(t.CreatedAt),
		UpdatedAt: formatUnixNano(t.UpdatedAt),
	}
}

type ListTimesInput struct {
	TicketIDs      []string `json:"ticket_ids,omitempty"`
	StartedAfter   string   `json:"started_after,omitempty"`
	StartedBefore  string   `json:"started_before,omitempty"`
	OmitEnded      bool     `json:"omit_ended,omitempty"`
}
type ListTimesOutput struct {
	Times []TimeDTO `json:"times"`
}

type GetTimeInput struct {
	ID string `json:"id"`
}
type GetTimeOutput struct {
	Time TimeDTO `json:"time"`
}

type CreateTimeInput struct {
	TicketID    string `json:"ticket_id"`
	StartedAt   string `json:"started_at"`
	EndedAt     string `json:"ended_at,omitempty"`
	Description string `json:"description,omitempty"`
}
type CreateTimeOutput struct {
	Time TimeDTO `json:"time"`
}

type UpdateTimeInput struct {
	ID          string  `json:"id"`
	TicketID    *string `json:"ticket_id,omitempty"`
	StartedAt   *string `json:"started_at,omitempty"`
	EndedAt     *string `json:"ended_at,omitempty"`
	Description *string `json:"description,omitempty"`
}
type UpdateTimeOutput struct {
	Time TimeDTO `json:"time"`
}

type DeleteTimeInput struct {
	ID string `json:"id"`
}
type DeleteTimeOutput struct {
	OK bool `json:"ok"`
}

func registerTimeTools(s *mcp.Server, getSession func(ctx context.Context) (*client.Session, error)) {
	mcp.AddTool(s, &mcp.Tool{
		Name:        "list_times",
		Description: "List time entries. Filter by ticket_ids, started_after/before (RFC 3339), or omit_ended.",
		Annotations: &mcp.ToolAnnotations{ReadOnly: true},
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in ListTimesInput) (*mcp.CallToolResult, ListTimesOutput, error) {
		if err := requireScope(ctx, "slowmo.read"); err != nil {
			return nil, ListTimesOutput{}, err
		}
		sess, err := getSession(ctx)
		if err != nil {
			return nil, ListTimesOutput{}, internalErr(err)
		}
		q := &api.TimeQuery{TicketIds: in.TicketIDs, OmitEnded: in.OmitEnded}
		if in.StartedAfter != "" {
			ns, err := parseRFC3339(in.StartedAfter)
			if err != nil {
				return nil, ListTimesOutput{}, &Error{Code: "invalid_input", Message: err.Error()}
			}
			q.StartedAfter = ns
		}
		if in.StartedBefore != "" {
			ns, err := parseRFC3339(in.StartedBefore)
			if err != nil {
				return nil, ListTimesOutput{}, &Error{Code: "invalid_input", Message: err.Error()}
			}
			q.StartedBefore = ns
		}
		times, err := sess.GetTimesCtx(ctx, q)
		if err != nil {
			return nil, ListTimesOutput{}, GRPCStatusToMCPError(err)
		}
		out := ListTimesOutput{Times: make([]TimeDTO, 0, len(times))}
		for _, t := range times {
			out.Times = append(out.Times, timeToDTO(t))
		}
		return summaryResult(fmt.Sprintf("%d times", len(out.Times))), out, nil
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "get_time",
		Description: "Get a single time entry by id.",
		Annotations: &mcp.ToolAnnotations{ReadOnly: true},
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in GetTimeInput) (*mcp.CallToolResult, GetTimeOutput, error) {
		if err := requireScope(ctx, "slowmo.read"); err != nil {
			return nil, GetTimeOutput{}, err
		}
		sess, err := getSession(ctx)
		if err != nil {
			return nil, GetTimeOutput{}, internalErr(err)
		}
		times, err := sess.GetTimesCtx(ctx, &api.TimeQuery{})
		if err != nil {
			return nil, GetTimeOutput{}, GRPCStatusToMCPError(err)
		}
		for _, t := range times {
			if t.Id == in.ID {
				return summaryResult(t.Description), GetTimeOutput{Time: timeToDTO(t)}, nil
			}
		}
		return nil, GetTimeOutput{}, &Error{Code: "not_found", Message: in.ID}
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "create_time",
		Description: "Create a time entry. started_at and ended_at are RFC 3339 strings. Omit ended_at for an open interval.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in CreateTimeInput) (*mcp.CallToolResult, CreateTimeOutput, error) {
		if err := requireScope(ctx, "slowmo.write"); err != nil {
			return nil, CreateTimeOutput{}, err
		}
		sess, err := getSession(ctx)
		if err != nil {
			return nil, CreateTimeOutput{}, internalErr(err)
		}
		started, err := parseRFC3339(in.StartedAt)
		if err != nil {
			return nil, CreateTimeOutput{}, &Error{Code: "invalid_input", Message: err.Error()}
		}
		t := &api.Time{TicketId: in.TicketID, StartedAt: started, Description: in.Description}
		if in.EndedAt != "" {
			ns, err := parseRFC3339(in.EndedAt)
			if err != nil {
				return nil, CreateTimeOutput{}, &Error{Code: "invalid_input", Message: err.Error()}
			}
			t.EndedAt = ns
		}
		if err := sess.CreateTimeCtx(ctx, t); err != nil {
			return nil, CreateTimeOutput{}, GRPCStatusToMCPError(err)
		}
		return summaryResult("created time"), CreateTimeOutput{Time: timeToDTO(t)}, nil
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "update_time",
		Description: "Partial update of a time entry.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in UpdateTimeInput) (*mcp.CallToolResult, UpdateTimeOutput, error) {
		if err := requireScope(ctx, "slowmo.write"); err != nil {
			return nil, UpdateTimeOutput{}, err
		}
		sess, err := getSession(ctx)
		if err != nil {
			return nil, UpdateTimeOutput{}, internalErr(err)
		}
		all, err := sess.GetTimesCtx(ctx, &api.TimeQuery{})
		if err != nil {
			return nil, UpdateTimeOutput{}, GRPCStatusToMCPError(err)
		}
		var existing *api.Time
		for _, t := range all {
			if t.Id == in.ID {
				existing = t
				break
			}
		}
		if existing == nil {
			return nil, UpdateTimeOutput{}, &Error{Code: "not_found", Message: in.ID}
		}
		if in.TicketID != nil {
			existing.TicketId = *in.TicketID
		}
		if in.Description != nil {
			existing.Description = *in.Description
		}
		for _, p := range []struct {
			in *string
			out *int64
		}{
			{in.StartedAt, &existing.StartedAt},
			{in.EndedAt, &existing.EndedAt},
		} {
			if p.in == nil {
				continue
			}
			if *p.in == "" {
				*p.out = 0
				continue
			}
			ns, err := parseRFC3339(*p.in)
			if err != nil {
				return nil, UpdateTimeOutput{}, &Error{Code: "invalid_input", Message: err.Error()}
			}
			*p.out = ns
		}
		if err := sess.UpdateTimeCtx(ctx, existing); err != nil {
			return nil, UpdateTimeOutput{}, GRPCStatusToMCPError(err)
		}
		return summaryResult("updated time"), UpdateTimeOutput{Time: timeToDTO(existing)}, nil
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "delete_time",
		Description: "Delete a time entry.",
		Annotations: &mcp.ToolAnnotations{Destructive: true},
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in DeleteTimeInput) (*mcp.CallToolResult, DeleteTimeOutput, error) {
		if err := requireScope(ctx, "slowmo.write"); err != nil {
			return nil, DeleteTimeOutput{}, err
		}
		sess, err := getSession(ctx)
		if err != nil {
			return nil, DeleteTimeOutput{}, internalErr(err)
		}
		if err := sess.DeleteTimeCtx(ctx, &api.Time{Id: in.ID}); err != nil {
			return nil, DeleteTimeOutput{}, GRPCStatusToMCPError(err)
		}
		return summaryResult("deleted"), DeleteTimeOutput{OK: true}, nil
	})
}
```

- [ ] **Step 3: Build.**

```bash
GOCACHE=$(pwd)/.cache/go-build go build ./...
```

Expected: clean.

- [ ] **Step 4: Commit.**

```bash
git add internal/mcpserver/times.go slowmo/client/times.go
git commit -m "feat(mcp): 5 time tools (list/get/create/update/delete)"
```

---

## Task 14: Amount tools (5 tools)

**Files:**
- Create: `internal/mcpserver/amounts.go`
- Modify: `slowmo/client/amounts.go` — add ctx-aware variants.

Pattern identical to times.go. The motivating example does CreateTime; CreateAmount has the same shape with `amount float64` + `amounted_at`.

- [ ] **Step 1: Add ctx-aware wrappers to `slowmo/client/amounts.go`.**

After the existing methods, add four ctx-aware variants:

```go
// GetAmountsCtx is GetAmounts but honors the caller's context.
func (s *Session) GetAmountsCtx(ctx context.Context, q *api.AmountQuery) ([]*api.Amount, error) {
	stream, err := s.amounts.GetAmounts(ctx, q)
	if err != nil {
		return nil, fmt.Errorf("there was an error connecting to the amounts API: %w", err)
	}
	return collectStream(stream)
}

// CreateAmountCtx is CreateAmount but honors the caller's context.
func (s *Session) CreateAmountCtx(ctx context.Context, a *api.Amount) error {
	if _, err := s.amounts.CreateAmount(ctx, a); err != nil {
		return fmt.Errorf("failed to create amount: %w", err)
	}
	return nil
}

// UpdateAmountCtx is UpdateAmount but honors the caller's context.
func (s *Session) UpdateAmountCtx(ctx context.Context, a *api.Amount) error {
	if _, err := s.amounts.UpdateAmount(ctx, a); err != nil {
		return fmt.Errorf("failed to update amount: %w", err)
	}
	return nil
}

// DeleteAmountCtx is DeleteAmount but honors the caller's context.
func (s *Session) DeleteAmountCtx(ctx context.Context, a *api.Amount) error {
	if _, err := s.amounts.DeleteAmount(ctx, a); err != nil {
		return fmt.Errorf("failed to delete amount: %w", err)
	}
	return nil
}
```

If the existing `amounts.go` does not import `context` (the original methods use `context.Background()` so it should already), make sure the import is present.

- [ ] **Step 2: Create `internal/mcpserver/amounts.go`.**

```go
package mcpserver

import (
	"context"
	"fmt"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"git.sr.ht/~mr_mattr/slowmonster/api"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/client"
)

type AmountDTO struct {
	ID          string  `json:"id"`
	TicketID    string  `json:"ticket_id"`
	Description string  `json:"description"`
	Amount      float64 `json:"amount"`
	AmountedAt  string  `json:"amounted_at"`
	CreatedAt   string  `json:"created_at"`
	UpdatedAt   string  `json:"updated_at"`
}

func amountToDTO(a *api.Amount) AmountDTO {
	return AmountDTO{
		ID: a.Id, TicketID: a.TicketId, Description: a.Description, Amount: a.Amount,
		AmountedAt: formatUnixNano(a.AmountedAt),
		CreatedAt:  formatUnixNano(a.CreatedAt),
		UpdatedAt:  formatUnixNano(a.UpdatedAt),
	}
}

type ListAmountsInput struct {
	TicketIDs       []string `json:"ticket_ids,omitempty"`
	AmountedAfter   string   `json:"amounted_after,omitempty"`
	AmountedBefore  string   `json:"amounted_before,omitempty"`
}
type ListAmountsOutput struct {
	Amounts []AmountDTO `json:"amounts"`
}

type GetAmountInput struct {
	ID string `json:"id"`
}
type GetAmountOutput struct {
	Amount AmountDTO `json:"amount"`
}

type CreateAmountInput struct {
	TicketID    string  `json:"ticket_id"`
	Amount      float64 `json:"amount"`
	AmountedAt  string  `json:"amounted_at,omitempty"`
	Description string  `json:"description,omitempty"`
}
type CreateAmountOutput struct {
	Amount AmountDTO `json:"amount"`
}

type UpdateAmountInput struct {
	ID          string   `json:"id"`
	TicketID    *string  `json:"ticket_id,omitempty"`
	Amount      *float64 `json:"amount,omitempty"`
	AmountedAt  *string  `json:"amounted_at,omitempty"`
	Description *string  `json:"description,omitempty"`
}
type UpdateAmountOutput struct {
	Amount AmountDTO `json:"amount"`
}

type DeleteAmountInput struct {
	ID string `json:"id"`
}
type DeleteAmountOutput struct {
	OK bool `json:"ok"`
}

func registerAmountTools(s *mcp.Server, getSession func(ctx context.Context) (*client.Session, error)) {
	mcp.AddTool(s, &mcp.Tool{
		Name:        "list_amounts",
		Description: "List amount entries. Filter by ticket_ids, amounted_after/before (RFC 3339).",
		Annotations: &mcp.ToolAnnotations{ReadOnly: true},
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in ListAmountsInput) (*mcp.CallToolResult, ListAmountsOutput, error) {
		if err := requireScope(ctx, "slowmo.read"); err != nil {
			return nil, ListAmountsOutput{}, err
		}
		sess, err := getSession(ctx)
		if err != nil {
			return nil, ListAmountsOutput{}, internalErr(err)
		}
		q := &api.AmountQuery{TicketIds: in.TicketIDs}
		if in.AmountedAfter != "" {
			ns, err := parseRFC3339(in.AmountedAfter)
			if err != nil {
				return nil, ListAmountsOutput{}, &Error{Code: "invalid_input", Message: err.Error()}
			}
			q.AmountedAfter = ns
		}
		if in.AmountedBefore != "" {
			ns, err := parseRFC3339(in.AmountedBefore)
			if err != nil {
				return nil, ListAmountsOutput{}, &Error{Code: "invalid_input", Message: err.Error()}
			}
			q.AmountedBefore = ns
		}
		amounts, err := sess.GetAmountsCtx(ctx, q)
		if err != nil {
			return nil, ListAmountsOutput{}, GRPCStatusToMCPError(err)
		}
		out := ListAmountsOutput{Amounts: make([]AmountDTO, 0, len(amounts))}
		for _, a := range amounts {
			out.Amounts = append(out.Amounts, amountToDTO(a))
		}
		return summaryResult(fmt.Sprintf("%d amounts", len(out.Amounts))), out, nil
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "get_amount",
		Description: "Get a single amount entry by id.",
		Annotations: &mcp.ToolAnnotations{ReadOnly: true},
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in GetAmountInput) (*mcp.CallToolResult, GetAmountOutput, error) {
		if err := requireScope(ctx, "slowmo.read"); err != nil {
			return nil, GetAmountOutput{}, err
		}
		sess, err := getSession(ctx)
		if err != nil {
			return nil, GetAmountOutput{}, internalErr(err)
		}
		amounts, err := sess.GetAmountsCtx(ctx, &api.AmountQuery{})
		if err != nil {
			return nil, GetAmountOutput{}, GRPCStatusToMCPError(err)
		}
		for _, a := range amounts {
			if a.Id == in.ID {
				return summaryResult(a.Description), GetAmountOutput{Amount: amountToDTO(a)}, nil
			}
		}
		return nil, GetAmountOutput{}, &Error{Code: "not_found", Message: in.ID}
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "create_amount",
		Description: "Log a numeric amount against a ticket. amounted_at defaults to now if omitted.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in CreateAmountInput) (*mcp.CallToolResult, CreateAmountOutput, error) {
		if err := requireScope(ctx, "slowmo.write"); err != nil {
			return nil, CreateAmountOutput{}, err
		}
		sess, err := getSession(ctx)
		if err != nil {
			return nil, CreateAmountOutput{}, internalErr(err)
		}
		amountedAt := time.Now().UTC().UnixNano()
		if in.AmountedAt != "" {
			ns, err := parseRFC3339(in.AmountedAt)
			if err != nil {
				return nil, CreateAmountOutput{}, &Error{Code: "invalid_input", Message: err.Error()}
			}
			amountedAt = ns
		}
		a := &api.Amount{TicketId: in.TicketID, Amount: in.Amount, AmountedAt: amountedAt, Description: in.Description}
		if err := sess.CreateAmountCtx(ctx, a); err != nil {
			return nil, CreateAmountOutput{}, GRPCStatusToMCPError(err)
		}
		return summaryResult(fmt.Sprintf("added %v", in.Amount)), CreateAmountOutput{Amount: amountToDTO(a)}, nil
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "update_amount",
		Description: "Partial update of an amount entry.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in UpdateAmountInput) (*mcp.CallToolResult, UpdateAmountOutput, error) {
		if err := requireScope(ctx, "slowmo.write"); err != nil {
			return nil, UpdateAmountOutput{}, err
		}
		sess, err := getSession(ctx)
		if err != nil {
			return nil, UpdateAmountOutput{}, internalErr(err)
		}
		all, err := sess.GetAmountsCtx(ctx, &api.AmountQuery{})
		if err != nil {
			return nil, UpdateAmountOutput{}, GRPCStatusToMCPError(err)
		}
		var existing *api.Amount
		for _, a := range all {
			if a.Id == in.ID {
				existing = a
				break
			}
		}
		if existing == nil {
			return nil, UpdateAmountOutput{}, &Error{Code: "not_found", Message: in.ID}
		}
		if in.TicketID != nil {
			existing.TicketId = *in.TicketID
		}
		if in.Amount != nil {
			existing.Amount = *in.Amount
		}
		if in.Description != nil {
			existing.Description = *in.Description
		}
		if in.AmountedAt != nil {
			if *in.AmountedAt == "" {
				existing.AmountedAt = 0
			} else {
				ns, err := parseRFC3339(*in.AmountedAt)
				if err != nil {
					return nil, UpdateAmountOutput{}, &Error{Code: "invalid_input", Message: err.Error()}
				}
				existing.AmountedAt = ns
			}
		}
		if err := sess.UpdateAmountCtx(ctx, existing); err != nil {
			return nil, UpdateAmountOutput{}, GRPCStatusToMCPError(err)
		}
		return summaryResult("updated amount"), UpdateAmountOutput{Amount: amountToDTO(existing)}, nil
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "delete_amount",
		Description: "Delete an amount entry.",
		Annotations: &mcp.ToolAnnotations{Destructive: true},
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in DeleteAmountInput) (*mcp.CallToolResult, DeleteAmountOutput, error) {
		if err := requireScope(ctx, "slowmo.write"); err != nil {
			return nil, DeleteAmountOutput{}, err
		}
		sess, err := getSession(ctx)
		if err != nil {
			return nil, DeleteAmountOutput{}, internalErr(err)
		}
		if err := sess.DeleteAmountCtx(ctx, &api.Amount{Id: in.ID}); err != nil {
			return nil, DeleteAmountOutput{}, GRPCStatusToMCPError(err)
		}
		return summaryResult("deleted"), DeleteAmountOutput{OK: true}, nil
	})
}
```

- [ ] **Step 3: Build.**

```bash
GOCACHE=$(pwd)/.cache/go-build go build ./...
```

Expected: clean.

- [ ] **Step 4: Commit.**

```bash
git add internal/mcpserver/amounts.go slowmo/client/amounts.go
git commit -m "feat(mcp): 5 amount tools (list/get/create/update/delete)"
```

---

## Task 15: Central registration + uncomment the wiring

**Files:**
- Create: `internal/mcpserver/register.go`
- Modify: `internal/mcpserver/server.go`

- [ ] **Step 1: Create `internal/mcpserver/register.go`.**

```go
package mcpserver

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"git.sr.ht/~mr_mattr/slowmonster/slowmo/client"
)

// RegisterAll registers every MCP tool on the given server. getSession is
// called from each tool handler to obtain the per-request slowmo Session
// that was attached to the request context by the auth middleware.
func RegisterAll(s *mcp.Server, getSession func(ctx context.Context) (*client.Session, error)) {
	registerUserTools(s, getSession)
	registerTicketTools(s, getSession)
	registerTimeTools(s, getSession)
	registerAmountTools(s, getSession)
}
```

- [ ] **Step 2: Uncomment the wiring in `internal/mcpserver/server.go`.**

Find the line in `New(...)`:

```go
	// Tools registered in Task 14 — RegisterAll(mcpSrv, s.sessionFromContext)
```

Replace it with:

```go
	RegisterAll(mcpSrv, s.sessionFromContext)
```

- [ ] **Step 3: Build + test.**

```bash
GOCACHE=$(pwd)/.cache/go-build go build ./...
GOCACHE=$(pwd)/.cache/go-build go test ./...
```

Expected: all PASS.

- [ ] **Step 4: Commit.**

```bash
git add internal/mcpserver/register.go internal/mcpserver/server.go
git commit -m "feat(mcp): wire all 19 tools through RegisterAll"
```

---

## Task 16: Smoke — `just test` + `just lint`

**Files:** (none modified unless lint findings require fixes)

- [ ] **Step 1: Run all unit tests.**

```bash
GOCACHE=$(pwd)/.cache/go-build just test
```

Expected: all packages PASS, including the new `internal/mcpserver/` tests. If `just` is not in PATH, fall back to `GOCACHE=$(pwd)/.cache/go-build go test -race ./...`.

- [ ] **Step 2: Run the linter.**

```bash
GOCACHE=$(pwd)/.cache/go-build just lint
```

If `just lint` is unavailable, run `go tool golangci-lint run --config ~/.config/golangci-lint/golangci-lint.yml --timeout 5m ./...` and `go tool nilaway ./...` directly. Skip if the tools fail to launch; note in the report.

Common findings to expect on the new MCP code:
- `errcheck` on `_ = json.NewEncoder(w).Encode(...)` — accept the `_` deliberately.
- `wrapcheck` on errors that already wrap with `%w`.
- `gocyclo`/`cyclop` on the registration functions — these are long but flat; consider extracting helpers only if the linter actually flags them.

Fix any findings in the new code (`internal/mcpserver/*`, `cmd/mcp/*`, the slowmo client ctx-variants). Do NOT touch unrelated pre-existing issues.

- [ ] **Step 3: If fixes were needed, commit each as `style(mcp): satisfy <linter> in <file>`.**

---

## Task 17: Integration test (manual instructions + an in-process exerciser)

**Files:**
- Create: `internal/mcpserver/integration_test.go`

A full end-to-end test requires the slowmonster server running. Like Plan 1's Task 20, this test runs only with the `integrationTest` build tag and assumes `just dev` has been started separately.

This test exercises: OAuth code flow → bearer token → MCP transport → `get_current_user` tool call → `create_ticket` tool call → `create_time` tool call → cleanup.

- [ ] **Step 1: Create the file.**

```go
//go:build integrationTest

package mcpserver_test

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"git.sr.ht/~mr_mattr/slowmonster/internal/mcpserver"
)

func slowmonsterBaseURL() string {
	if v := os.Getenv("SLOWMOSRV_INTEGRATION_URL"); v != "" {
		return v
	}
	return "http://localhost:8080"
}

func grpcHostPort() (string, int) {
	host := os.Getenv("SLOWMOSRV_INTEGRATION_GRPC_HOST")
	if host == "" {
		host = "localhost"
	}
	port := 50051
	if v := os.Getenv("SLOWMOSRV_INTEGRATION_GRPC_PORT"); v != "" {
		_, _ = json.Unmarshal([]byte(v), &port)
	}
	return host, port
}

func TestMCPServer_EndToEnd(t *testing.T) {
	base := slowmonsterBaseURL()

	// Step 1: login + register OAuth client + complete code flow (reusing the
	// pattern from Plan 1's integration test). For brevity here we use a
	// pre-issued token from the environment; the comments show how to obtain one.
	tok := os.Getenv("SLOWMCP_INTEGRATION_TOKEN")
	if tok == "" {
		t.Skip("set SLOWMCP_INTEGRATION_TOKEN to a valid OAuth access token (run web/oauth_integration_test.go first to capture one) and re-run")
	}

	// Step 2: spin up cmd/mcp in-process.
	grpcHost, grpcPort := grpcHostPort()
	cfg := mcpserver.Config{
		Listen:          ":0", // pick an ephemeral port
		PublicURL:       "http://localhost:0/",
		ASIssuer:        base + "/",
		ASMetadataURL:   base + "/.well-known/oauth-authorization-server",
		JWKSURL:         base + "/oauth/jwks",
		GRPCHost:        grpcHost,
		GRPCPort:        grpcPort,
		GRPCSkipTLS:     true,
		ScopesSupported: []string{"slowmo.read", "slowmo.write"},
	}
	_, _ = url.Parse, sha256.Sum256
	_, _, _ = cookiejar.New, http.NewRequest, strings.Contains
	_, _, _, _ = httptest.NewServer, base64.RawURLEncoding, io.ReadAll, mcp.Implementation{}

	// The full wire-up here is non-trivial — see the next step for what to add.
	srv, err := mcpserver.New(cfg)
	if err != nil {
		t.Fatalf("server new: %v", err)
	}
	defer func() { _ = srv.Stop(context.Background()) }()

	t.Skip("end-to-end MCP integration test stub; expand once Plan 1 integration tooling can mint tokens directly")
}
```

This test is a stub. A complete end-to-end test should be expanded once the test harness can mint OAuth tokens on demand from the dev keypair. For now, the file exists as a placeholder + compiles under the build tag.

- [ ] **Step 2: Confirm it compiles.**

```bash
GOCACHE=$(pwd)/.cache/go-build go vet -tags integrationTest ./internal/mcpserver/...
GOCACHE=$(pwd)/.cache/go-build go test -tags integrationTest -c -o /tmp/mcp_integration ./internal/mcpserver/
```

Expected: no output / binary produced.

- [ ] **Step 3: Commit.**

```bash
git add internal/mcpserver/integration_test.go
git commit -m "test(mcp): integration test stub (compiles under -tags integrationTest)"
```

- [ ] **Step 4: Document the manual smoke procedure as the user-facing acceptance criterion.**

The plan is complete when the human has, with the merged code:

1. Started `just dev` and migrated the DB (which now applies migrations 28+? — no, the AS migrations 24-27 are already on staging, so `just dev` works as-is).
2. Built `cmd/mcp` and run it pointing at `localhost:50051` and `http://localhost:8080`.
3. Pointed Claude Desktop (or another MCP client) at the local MCP endpoint after going through the OAuth flow.
4. Run the motivating prompt: *"add 4 hours to the 'exercise' ticket starting at 8 this morning"* — and observed a `Time` row created on the right ticket.

The integration test stub in this task documents the shape of what the eventual automated test will be; for now, treat it as a placeholder.

---

## Wrap-up

After Task 17 lands and the manual smoke succeeds, this plan is complete and the MCP server can be deployed alongside `cmd/server`. Production deployment (Dockerfile entry, deploy script extension, SLOWMCP_* env in production config) is out of scope for this plan — that's deployment work, not feature work.
