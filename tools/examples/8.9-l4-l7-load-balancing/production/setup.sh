#!/usr/bin/env bash
set -euo pipefail

DIR="$(cd "$(dirname "$0")" && pwd)"

docker network create lb89-net >/dev/null 2>&1 || true

start_if_missing() {
  local name="$1"
  shift
  if docker ps -a --format '{{.Names}}' | grep -qx "$name"; then
    echo "$name already exists, skip"
  else
    docker run -d --name "$name" "$@" >/dev/null
    echo "$name started"
  fi
}

start_if_missing lb89-backend-a --network lb89-net \
  -v "$DIR/nginx-backend-a.conf:/etc/nginx/nginx.conf:ro" \
  nginx:1.27.5-alpine

start_if_missing lb89-backend-b --network lb89-net \
  -v "$DIR/nginx-backend-b.conf:/etc/nginx/nginx.conf:ro" \
  nginx:1.27.5-alpine

sleep 1

start_if_missing lb89-front --network lb89-net \
  -p 41080:41080 -p 41081:41081 \
  -v "$DIR/nginx-front.conf:/etc/nginx/nginx.conf:ro" \
  nginx:1.27.5-alpine

sleep 1
echo "setup ok"
