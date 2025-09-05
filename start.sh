#!/usr/bin/env bash
set -euo pipefail

# Simple runner for API + UI
# - Loads env from configs/.env if present
# - Defaults PORT=8080 and BINANCE_BASE_URL to testnet if unset
# - Starts the Go server (serves API and web/)

ROOT_DIR=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
cd "$ROOT_DIR"

ENV_FILE="configs/.env"
if [[ -f "$ENV_FILE" ]]; then
  echo "[start] Loading $ENV_FILE"
  set -a
  # shellcheck disable=SC1090
  source "$ENV_FILE"
  set +a
else
  echo "[start] No configs/.env found (using environment/defaults)"
fi

: "${PORT:=8080}"
: "${BINANCE_BASE_URL:=https://testnet.binancefuture.com}"

case "${1:-run}" in
  run)
    echo "[start] Starting server on :$PORT (BINANCE_BASE_URL=$BINANCE_BASE_URL)"
    exec go run ./cmd/server
    ;;
  build)
    echo "[start] Building binary to bin/server"
    mkdir -p bin
    go build -o bin/server ./cmd/server
    echo "[start] Run with: PORT=$PORT ./bin/server"
    ;;
  test)
    echo "[start] Running tests"
    exec go test ./...
    ;;
  *)
    echo "Usage: $0 [run|build|test]" >&2
    exit 2
    ;;
esac

