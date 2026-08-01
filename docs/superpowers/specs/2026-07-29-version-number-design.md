# Version Number for Build/Deploy

Date: 2026-07-29
Status: approved

## Goal

Every build/deploy of the slowmonster server gets a semver version number and a
build datetime. The version is:

- auto-incremented (patch bump) by the deploy script,
- shown in the web UI,
- exposed by the CLI (`slowmo version` and `slowmo --version`),
- queryable from the server over gRPC.

## Decisions

- **Source of truth: git tags.** A single shared `vX.Y.Z` tag series for the
  whole repo (the old `api/`, `server/`, `slowmo/`-prefixed `v0.0.1` tags are
  abandoned, left in place). Latest tag today: `v0.0.1`.
- **Auto-bump patch on deploy.** `scripts/deploy` computes the next patch
  version from the latest `v*` tag, tags HEAD, and pushes the tag. Minor/major
  bumps are done by manually tagging before deploying.
- **Version datetime = build time**, captured at compile time in UTC and baked
  into the binary via `-ldflags -X`.
- **CLI shows both its own version and the server's.**

## Components

### 1. `internal/version` package (new)

```go
package version

// Set via -ldflags "-X git.sr.ht/~mr_mattr/slowmonster/internal/version.Version=..."
var (
    Version   = "dev" // semver tag, or `git describe` output for local builds
    BuildTime = ""    // RFC3339 UTC, e.g. 2026-07-29T18:04:11Z
)
```

Helpers:

- `String() string` — `"v0.0.2 (built 2026-07-29T18:04:11Z)"`; omits the
  parenthetical when `BuildTime` is empty.
- `BuildTimeParsed() (time.Time, bool)` — parses `BuildTime`, `false` when
  empty/invalid.

**Convention note:** these are pure data accessors with no I/O or downstream
calls; they take no `context.Context` (agreed exception to the ctx-first
rule).

### 2. gRPC exposure: `api/version.proto` (new)

```proto
service VersionServ {
  rpc GetVersion(GetVersionRequest) returns (GetVersionResponse);
}
message GetVersionRequest {}
message GetVersionResponse {
  string version = 1;
  string build_time = 2; // RFC3339 UTC; empty when unknown
}
```

(`build_time` is a string, not `google.protobuf.Timestamp`: no proto in this
repo uses well-known types — timestamps cross the API as strings — and the
build time is already stored as an RFC3339 string in `internal/version`.)

- Generated with `just generate`; handler in `api/version_handler.go` returns
  values from `internal/version`.
- Registered on `Server` in `api/server.go` like the other services.
- `"/api.VersionServ/GetVersion"` added to the `noAuth` allowlist in
  `internal/auth/interceptor.go` (alongside the health check). It exposes
  nothing sensitive and lets `slowmo version` work before login.

### 3. Web UI

The `footer` template in `web/templates/layout.html` gains a small muted line:

```
v0.0.2 · 2026-07-29 18:04 UTC
```

- Rendered from `internal/version` via template `FuncMap` functions (e.g.
  `appVersion`, `appBuildTime`) registered where the templates are parsed —
  version is process-global, so it is not threaded through per-handler data
  structs.
- When `BuildTime` is empty (dev), show just the version.
- Styled small/muted in `web/static/style.css` so it doesn't compete with the
  bottom nav.

### 4. CLI

- New `slowmo version` subcommand:
  - prints the CLI's own `internal/version` values,
  - then calls `VersionServ.GetVersion` on the configured server and prints
    its version + build time,
  - server unreachable/unconfigured → prints a warning line for the server
    part and still exits 0 (the CLI's own version was reported).
- Root command sets `cobra.Command.Version` from `internal/version`, enabling
  `slowmo --version` and the version line in `--help` output.

Example output:

```
slowmo (client): v0.0.2 (built 2026-07-29T18:04:11Z)
server:          v0.0.2 (built 2026-07-29T18:04:11Z)
```

### 5. `scripts/deploy` changes

Replace the short-SHA version with semver:

1. `git fetch --tags origin`.
2. Latest tag = `git tag -l 'v*' --sort=-v:refname | head -1` (prefixed tags
   like `api/v0.0.1` don't match `v*`). No tag at all → start at `v0.0.1`.
3. If HEAD already carries a `v*` tag (re-deploy, or a manual minor/major
   bump), **reuse it** — no new tag.
4. Otherwise bump patch, create an annotated tag on HEAD (message includes
   env + short SHA), and **push the tag to origin before building** — a push
   failure aborts the deploy.
5. Build all three binaries (`server`, `migrate`, `mcp`) with
   `-ldflags "-X ...Version=$version -X ...BuildTime=$(date -u +%FT%TZ)"`
   (keeping the existing static-link flags).
6. S3 artifact path and SSM comment use the semver tag instead of the SHA
   (e.g. `s3://$BUCKET/slowmonster/v0.0.2/server`).

Staging-then-prod of the same commit deploys the same tag (step 3).

### 6. `justfile` changes

`build` and `install` recipes stamp local builds:

```
Version=$(git describe --tags --match 'v*' --always --dirty)   # e.g. v0.0.1-4-g6c978c2-dirty; --match excludes the old api/-, server/-, slowmo/-prefixed tags
BuildTime=$(date -u +%FT%TZ)
```

so dev binaries report something truthful instead of `dev`.

## Error handling

- Deploy: tag computation/push failures abort before anything is uploaded.
- Server handler: infallible (returns package variables verbatim).
- CLI: server-version fetch failure is a per-line warning, never a non-zero
  exit.
- Web: never blocks rendering; worst case the footer shows `dev`.

## Testing (Go-only scope, agreed)

- `internal/version`: `String()` / `BuildTimeParsed()` with and without
  ldflags values set.
- `api/version_handler_test.go`: GetVersion returns the package values,
  following the existing handler-test pattern.
- `slowmo/cmd`: `version` subcommand test with a fake client — server
  reachable and unreachable paths.
- Web: template render test asserting the footer contains the version string.
- The deploy-script bump logic is bash and is not unit-tested; it is exercised
  by the first real deploy.

## Out of scope

- No CHANGELOG generation, no CI, no per-component versions, no version
  persistence in the database, no migration-binary version reporting beyond
  the stamped variables.
