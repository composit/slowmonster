# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Project

Slowmonster is a time/activity tracker. Module path: `git.sr.ht/~mr_mattr/slowmonster`. It produces three binaries:

- `cmd/server` — runs the gRPC API (default :50051) and HTTP web frontend (default :8080) in the same process via `errgroup`.
- `cmd/migrate` — applies SQL migrations from `internal/migrations/` (embedded via `//go:embed *.sql`, run with `golang-migrate`).
- `cmd/slowmo` — Cobra+Viper CLI/TUI client that talks to the gRPC API.

Deployment infrastructure lives outside this repo at `/home/matt/codes/dply/sr.ht/mr_mattr/infra`.

## Commands

This project uses `just` (see `justfile`). Common recipes:

- `just test [path]` — `go test -race ./...`
- `just test-integration` — adds `-tags integrationTest` (integration tests are gated by this build tag)
- `just lint` — runs `golangci-lint` (repo-vendored `.golangci.yml`; fails if it has drifted from your global `~/.config/golangci-lint/golangci-lint.yml`, so re-vendor with `cp` after editing the global) **and** `nilaway`. CI (`.build.yml`) runs only `golangci-lint` against the same vendored file — **not** `nilaway`, which gets OOM-killed on the shared runner; nil coverage in CI comes from golangci-lint's `nilerr`/`nilnil` linters and govet's `nilness` pass.
- `just format` — `gofumpt` + `goimports -local git.sr.ht/~mr_mattr/slowmonster` over all `*.go` except `*.pb.go`
- `just generate` — regenerates `api/*.pb.go` and `api/*_grpc.pb.go` from `api/*.proto`
- `just dev` — brings up the full local stack (Postgres + keygen + migrate + server with hot-reload via `air`)
- `just seed` — loads `dev/seed.sql` into the dev db
- `just install` — `go install ./cmd/slowmo`, stamping the semver version + build time via `git describe` ldflags
- `just build` — static Linux binaries for `server`, `migrate`, and `mcp` into `build/`, stamping the semver version + build time via `git describe` ldflags
- `just deploy <prod|staging>` — calls `scripts/deploy`, which auto-bumps the patch version by tagging HEAD (reuses HEAD's existing `v*` tag on re-deploy), pushes the tag, builds (stamping version + build time via ldflags), uploads to S3, and runs migrations + restart on the bastion via SSM
- `just gen-zones` — regenerates `internal/timezones/zones.go` from system tzdata

Run a single test: `just test -run TestName ./internal/tickets/...`. Tools like `air`, `nilaway`, and `golangci-lint` are pinned via Go's `tool` directive in `go.mod` — invoke them with `go tool <name>`.

## Architecture

The codebase has three roughly orthogonal layers, plus shared internals.

### `api/` — gRPC + protobuf surface

One `.proto` per resource (`amount`, `invoice`, `report`, `session`, `ticket`, `time`, `user`), plus generated `*.pb.go` / `*_grpc.pb.go` and a hand-written `*_handler.go` per resource. `Server` (in `server.go`) embeds every `Unimplemented*Server` and registers all services on a single `grpc.Server`. Handlers are thin: they extract the user ID from the context (set by the auth interceptor), call into `internal/*`, and convert between protobuf and domain types. `auth.go` wires `RealAuth` (production) into the `Authenticator` interface so tests can inject fakes.

### `web/` — HTTP frontend

Server-rendered HTML using `html/template` and `embed.FS` for both `templates/*.html` and `static/*`. Routes are registered with the Go 1.22+ `http.ServeMux` pattern syntax (`POST /tickets/{id}/close`, etc.) in `server.go`. Most routes are wrapped in `h.requireAuth`; cookie-based auth verifies the JWT against the same ECDSA public key used by the gRPC interceptor. This frontend talks **directly to the database via the `internal/*` packages**, not through the gRPC API.

### `slowmo/` — Cobra CLI + Bubbletea TUI

`slowmo/cmd/` defines all subcommands; `root.go` builds the tree (`login`, `start`, `stop`, `add`, `list`, `closed`, `times`, `report`, `invoice`, `sync`, etc.) and stashes a `*App` (containing a gRPC `client.Session` and a `ui.Terminal`) on `cmd.Context()`. `slowmo/client/` is the gRPC client wrapper. `slowmo/tui/` is the Bubbletea program launched by the bare `slowmo` command. `slowmo/sync/` implements offline-edit sync — see below. Config lives at `$XDG_CONFIG_HOME/slowmo/config.yaml`; auth token at `$XDG_STATE_HOME/slowmo/token`.

### `slowmo/sync/` — filesystem ticket sync

The point of this package is to mirror the server's ticket tree onto disk as editable YAML so tickets can be worked on in an editor (Vim) and pushed back. It is a **full mirror**, not an incremental diff: every pull refetches everything.

**`slowmo sync pull`** (`cmd/sync.go` → `sync.Pull`, `pull.go`) fetches all tickets, then batch-fetches all their times and amounts, groups tickets into a parent/child forest (`indexTickets`), and writes the tree recursively (`writeTicketTree`). It then renders the priorities page and runs + writes the server reports.

**On-disk layout** rooted at the data dir — `$XDG_DATA_HOME/slowmo/tickets/` (default `~/.local/share/slowmo/tickets/`), overridable via the `sync_dir` Viper key (`paths.go`, `ResolveDataDir`/`DataDir`). Directory nesting mirrors the ticket hierarchy; each ticket is a directory **named by its short ID (last 8 chars of the UUID, `ShortID`)**, and children are subdirectories of their parent:

```
<dataDir>/
  <rootShortID>/
    ticket.slowmo.yaml     # the FileTicket (see below)
    notes.slowmo.md        # ticket notes; the yaml's `notes` field points here ("./notes.slowmo.md")
    <childShortID>/        # nested child ticket, same structure, recursively
      ticket.slowmo.yaml
      ...
  priorities.md            # editable reorder page for all OPEN tickets (mirrors `slowmo reorder`); saving it applies the reorder, then runs a full pull
  priorities.errors.md     # last apply error from pushing priorities.md
  reports/<name>.md        # rendered report markdown; reports/.trash/ for removed ones
  .state.json              # sync state (NOT a ticket)
  .trash/                  # tickets removed on the server, moved here timestamped
```

**The `ticket.slowmo.yaml` schema** is `FileTicket` (`marshal.go`). Key fields: `description`, `priority`, `start_time`/`closed_at`/`completed_at` (formatted with `display.EditFormat`; the literal `NOW` is resolved to the current time on parse), `recurrence_count`+`recurrence_unit` (must be set together), `notes` (always the relative path `./notes.slowmo.md`), `times`/`amounts` (editable sub-records), `slowmo: true` marker, and machine-managed `last_synced`/`sync_errors`. `child_tickets` is a list of strings of the form `./<childShortID>/ticket.slowmo.yaml - p<priority> - <description>` (the `p<priority>` segment is omitted for children with no priority) — **closed children are omitted**. The `p<priority>` segment is **editable**: on push, changing it updates the child's priority and removing it clears the priority (a deleted line leaves the child untouched; a child changed server-side since the last pull is skipped with a warning). A plain-text entry creates a new child, optionally prefixed `p<N> - ` to set its priority.

**Parent linkage** is recorded on each child by the `parent` field (`omitempty`): `../ticket.slowmo.yaml - <parent description>` — the fixed relative path up to the parent's file (`ParentPath()`) plus the parent's description, mirroring the `child_tickets` format on the parent side. Root tickets omit it. The field is **informational only**: on push the authoritative parent is still derived *structurally* from the ticket's position in the directory tree (`resolveParentFullID` → `ParentShortIDFromPath` → `.state.json` UUID lookup, `push.go`), so hand-editing a `parent:` line cannot re-parent a ticket. `MarshalFileTicket` takes the parent `*api.Ticket` (nil for roots) and `writeTicketTree` threads it down the recursion.

**`.state.json`** (`state.go`, `State`) maps each short ID → `{full_id, updated_at}`, plus report write-times and `last_pull`. It is the bridge between the short IDs used on disk and the full UUIDs the API needs, and its `updated_at` drives conflict detection. Its existence also signals the sync workflow is "initialized" (`IsInitialized`).

**`slowmo sync push --file <path>`** (`push.go`) reads one `ticket.slowmo.yaml` (or `priorities.md`, which is handled specially: it applies the reorder and then runs a full `Pull`, because the reorder bumps `updated_at` on every open ticket and would otherwise leave every local file stale and conflicting), diffs it against the server, and pushes. If the server's `updated_at` has moved since the recorded pull it refuses with `ErrTicketConflict` ("run 'slowmo sync pull' first"). Push failures are written back into the file's `sync_errors` field rather than only printed.

**Auto-sync** (`cmd/autosync.go`): commands marked with `withTicketSync` (the ticket-mutating ones) trigger a full `Pull` in the root `PersistentPostRunE` after they succeed — but only if the sync dir is already initialized, so users who never opted into the filesystem workflow are untouched. Auto-sync failures are warnings, never command errors.

**Trash lifecycle:** `pull` tracks which short IDs the server returned; any locally-present ticket dir no longer on the server is moved to `.trash/<shortID>_<nanos>` (`trashRemovedTickets`), and removed reports are trashed the same way. Report failures never abort a pull — `finalizePull` saves state before returning the report error so ticket progress is never lost.

### `internal/` — shared core

- `database/` — global `pgxpool.Pool` set once at startup by `SetPool`; queries throughout the codebase reference `database.Pool` directly (no per-request injection).
- `tickets/`, `invoice/`, `reports/` — domain logic, called by both `api/` handlers and `web/` handlers.
- `auth/` — `Login` issues ECDSA-signed JWTs (P-521); `Interceptor.Unary` / `Interceptor.Stream` validate the JWT on every gRPC call except those listed in the `noAuth` allowlist (see `internal/auth/interceptor.go`; currently session create, user create, version, and the gRPC health check). The interceptor injects `userID` (a `uuid.UUID`) into the context — handlers read it via `getUserIDFromContext`.
- `keys/` — context keys (`RequestIDMetadataKey`, request ID generation) shared between auth and logging.
- `logging/` — `slog` handler that pulls `request_id` and similar fields off the context.
- `migrations/` — numbered `up`/`down` SQL migrations embedded into the `migrate` binary.
- `timezones/` — generated list of IANA zones used by the user-timezone setting.

### Auth keys

The server needs an ECDSA P-521 keypair (`private.pem` / `public.pem`). In dev these are generated by the `keygen` compose service into a shared volume. In prod they come from `XDG_CONFIG_HOME/slowmonster/keys/` (defaults). Both gRPC and web handlers verify tokens with the **public** key; only `cmd/server` (for issuing tokens during login) needs the private key.

### Configuration

All three binaries use Viper. Env-var prefixes: `SLOWMOSRV_*` for the server (`SLOWMOSRV_DB_HOST`, `SLOWMOSRV_GRPC_PORT`, etc.), `SLOWMO_*` for the CLI. By default `cmd/server` and `cmd/migrate` read `$XDG_CONFIG_HOME/slowmonster/config.{yaml,toml,...}` (defaulting to `~/.config/slowmonster/`), falling back to the legacy `~/.slowmosrv.{yaml,toml,...}` (searching `$HOME` then `.`, with a deprecation warning) and finally to env vars alone when no file exists (see `internal/srvconfig`); the CLI reads `$XDG_CONFIG_HOME/slowmo/config.yaml`.

Both `cmd/server` and `cmd/migrate` accept an explicit config file via the `-config` flag or the `SLOWMOSRV_CONFIG_FILE` env var (the flag wins). When set, that exact file is loaded instead of the default search paths, and a read failure is fatal (since the operator clearly intended to load it).

## Conventions specific to this repo

- **Generated files**: anything matching `*.pb.go` is generated — don't edit by hand. Run `just generate` after editing a `.proto`.
- **DB queries**: use `pgx.NamedArgs` (already standard in `internal/tickets/ticket.go` and elsewhere). New queries should follow the `@param`-style placeholders, not `$1`.
- **Errors**: each package defines exported sentinel errors (`ErrNotFound`, `ErrCycleDetected`, `ErrUnclosedDescendants`, etc.) and wraps with `fmt.Errorf("...: %w", err)`. Callers compare with `errors.Is`.
- **Logging**: `slog` only. The server installs a context-aware handler (`logging.NewContextHandler`) at startup so `slog.InfoContext(ctx, ...)` picks up `request_id` automatically — always pass the context.
- **Integration tests**: gated by `//go:build integrationTest`; require a live Postgres (use `just dev` first, then `just test-integration`).
