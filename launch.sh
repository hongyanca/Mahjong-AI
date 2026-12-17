#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "$0")"

AI_COUNT="${AI_COUNT:-3}"
SERVER_HOST="${SERVER_HOST:-0.0.0.0}"
SERVER_PORT="${SERVER_PORT:-9999}"
WS_PORT="${WS_PORT:-8888}"
HTTP_PORT="${HTTP_PORT:-8080}"
MODEL_DIR="${MODEL_DIR:-model/onnx}"

mkdir -p bin
if [[ ! -x bin/mahjong-server ]]; then
  echo "Building bin/mahjong-server..."
  go build -o bin/mahjong-server ./cmd/server
fi

echo "=========================================="
echo "Game URL: http://127.0.0.1:${HTTP_PORT}/"
echo "WebSocket port: ${WS_PORT} (TCP: ${SERVER_PORT}, AI: ${AI_COUNT})"
echo "Press Ctrl+C to stop."
echo "=========================================="

exec ./bin/mahjong-server \
  -host "$SERVER_HOST" \
  -port "$SERVER_PORT" \
  -ws-port "$WS_PORT" \
  -http-port "$HTTP_PORT" \
  -ai "$AI_COUNT" \
  -model-dir "$MODEL_DIR" \
  "$@"
