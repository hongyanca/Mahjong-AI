#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "$0")"

PYTHON=".venv/bin/python"
WEBSOCKIFY=".venv/bin/websockify"

if [[ ! -x "$PYTHON" || ! -x "$WEBSOCKIFY" ]]; then
  echo "Error: .venv not found or missing websockify. Run uv venv & install dependencies first." >&2
  exit 1
fi

AI_COUNT="${AI_COUNT:-3}"
SERVER_HOST="${SERVER_HOST:-0.0.0.0}"
SERVER_PORT="${SERVER_PORT:-9999}"
WS_PORT="${WS_PORT:-8888}"
HTTP_PORT="${HTTP_PORT:-8080}"

PIDS=()

cleanup() {
  trap - INT TERM EXIT
  echo ""
  echo "Stopping Mahjong-AI services..."
  for pid in "${PIDS[@]:-}"; do
    if kill -0 "$pid" 2>/dev/null; then
      kill "$pid" 2>/dev/null || true
    fi
  done
  wait 2>/dev/null || true
}

trap cleanup INT TERM EXIT

"$PYTHON" online_game/server.py -A "$AI_COUNT" -H "$SERVER_HOST" -P "$SERVER_PORT" "$@" &
PIDS+=($!)

"$WEBSOCKIFY" "$WS_PORT" "127.0.0.1:$SERVER_PORT" &
PIDS+=($!)

"$PYTHON" -m http.server "$HTTP_PORT" -d online_game/web_client &
PIDS+=($!)

sleep 1

echo "=========================================="
echo "Game URL: http://127.0.0.1:${HTTP_PORT}/"
echo "WebSocket port: ${WS_PORT} (TCP server: ${SERVER_PORT}, AI: ${AI_COUNT})"
echo "Press Ctrl+C to stop all services."
echo "=========================================="

wait
