#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/../dev" && pwd)"

docker compose --file "$SCRIPT_DIR/docker-compose.yml" exec -T db \
    psql -U slowmonster -d slowmonster < "$SCRIPT_DIR/seed.sql"
