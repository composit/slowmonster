set shell := ["bash", "-euo", "pipefail", "-c"]

compose_dir := justfile_directory() / "dev"
version_pkg := "git.sr.ht/~mr_mattr/slowmonster/internal/version"

# Format Go source files (excluding protobuf)
format:
    fd -e go -E '*.pb.go' | xargs go tool gofumpt -w
    fd -e go -E '*.pb.go' | xargs go tool goimports -w -local git.sr.ht/~mr_mattr/slowmonster

# Run tests with race detection
test *FLAGS:
    go test -race {{ FLAGS }} ./...

# Run integration tests
test-integration *FLAGS:
    go test -race -tags integrationTest {{ FLAGS }} ./...

# Run linters against the repo-vendored .golangci.yml (CI uses the same copy).
# Locally, fail if that copy has drifted from your global config so the two stay
# in sync; skip the drift check where the global config is absent (e.g. CI).
lint:
    #!/usr/bin/env bash
    set -euo pipefail
    global="$HOME/.config/golangci-lint/golangci-lint.yml"
    if [ -f "$global" ] && ! diff -q "$global" .golangci.yml >/dev/null; then
        echo "error: .golangci.yml has drifted from $global" >&2
        echo "  reconcile them (e.g. cp \"$global\" .golangci.yml) and commit the update." >&2
        exit 1
    fi
    go tool golangci-lint run --config .golangci.yml --timeout 5m
    go tool nilaway ./...

# Generate protobuf Go code
generate:
    protoc --go_out=paths=source_relative:. --go-grpc_out=paths=source_relative:. api/*.proto

# Start local dev environment
dev:
    podman compose --file {{ compose_dir }}/docker-compose.yml down
    podman compose --file {{ compose_dir }}/docker-compose.yml build
    podman compose --file {{ compose_dir }}/docker-compose.yml up -d db
    @printf 'Waiting for db...'
    @while ! podman compose --file {{ compose_dir }}/docker-compose.yml exec db pg_isready -U slowmonster >/dev/null 2>&1; do printf '.'; sleep 1; done
    @echo ' ready'
    podman compose --file {{ compose_dir }}/docker-compose.yml up keygen
    podman compose --file {{ compose_dir }}/docker-compose.yml up migrate
    podman compose --file {{ compose_dir }}/docker-compose.yml up server

# Seed the local dev database
seed:
    podman compose --file {{ compose_dir }}/docker-compose.yml exec -T db \
        psql -U slowmonster -d slowmonster < dev/seed.sql

# Clear stuck podman state
clear-dev:
    podman compose --file {{ compose_dir }}/docker-compose.yml down --remove-orphans

# --match 'v*' skips the legacy api/-, server/-, slowmo/-prefixed tags

# Install slowmo CLI locally
install:
    v="$(git describe --tags --match 'v*' --always --dirty)"; \
    bt="$(date -u +%FT%TZ)"; \
    go install -ldflags "-X {{ version_pkg }}.Version=$v -X {{ version_pkg }}.BuildTime=$bt" ./cmd/slowmo

# --match 'v*' skips the legacy api/-, server/-, slowmo/-prefixed tags

# Build server, migrate, and mcp binaries
build:
    mkdir -p build
    v="$(git describe --tags --match 'v*' --always --dirty)"; \
    bt="$(date -u +%FT%TZ)"; \
    ldflags="-extldflags '-static' -X {{ version_pkg }}.Version=$v -X {{ version_pkg }}.BuildTime=$bt"; \
    CGO_ENABLED=0 go build -ldflags "$ldflags" -o build/server ./cmd/server; \
    CGO_ENABLED=0 go build -ldflags "$ldflags" -o build/migrate ./cmd/migrate; \
    CGO_ENABLED=0 go build -ldflags "$ldflags" -o build/mcp ./cmd/mcp

# Deploy to prod or staging (e.g. `just deploy staging`)
deploy env:
    ./scripts/deploy {{ env }}

# Regenerate the IANA timezone list (reads /usr/share/zoneinfo or Go's bundled tzdata)
gen-zones:
    go run ./internal/timezones/gen/main.go
    go tool gofumpt -w internal/timezones/zones.go

# Delete this worktree's Syncthing *.sync-conflict-* files (they break `go build`) and flag conflict branches
sweep-conflicts:
    #!/usr/bin/env bash
    set -euo pipefail
    mapfile -t files < <(find . -name '*sync-conflict*' -type f)
    if (( ${#files[@]} )); then
        printf '%s\n' "${files[@]}"
        rm -- "${files[@]}"
        echo "Swept ${#files[@]} conflict file(s)."
    else
        echo "No sync-conflict files."
    fi
    branches="$(git for-each-ref --format='%(refname:short)' 'refs/heads/*sync-conflict*')"
    if [ -n "$branches" ]; then
        echo "⚠ sync-conflict branches present — delete manually once you confirm they hold no unique commits (git log main..<branch>):"
        echo "$branches"
    fi
