#!/usr/bin/env bash
set -euo pipefail
DIR="$(cd "$(dirname "$0")" && pwd)"
NET=luban76-2-net
PG=luban76-2-pg
APP=luban76-2-app

cleanup() {
  docker rm -f "$APP" "$PG" >/dev/null 2>&1 || true
  docker network rm "$NET" >/dev/null 2>&1 || true
}
trap cleanup EXIT

if [ ! -x "$DIR/app" ]; then
  docker run --rm -v "$DIR:/work" -w /work golang:1.27.1-bookworm \
    sh -lc 'export PATH=/usr/local/go/bin:$PATH; CGO_ENABLED=0 go build -o app .'
fi

chmod 644 "$DIR/schema.sql" 2>/dev/null || true
docker network create "$NET" >/dev/null
docker run -d --name "$PG" --network "$NET" \
  -e POSTGRES_USER=luban -e POSTGRES_PASSWORD=luban -e POSTGRES_DB=luban \
  -v "$DIR/schema.sql:/docker-entrypoint-initdb.d/schema.sql:ro" \
  postgres:16-alpine >/dev/null

ready=0
for _ in $(seq 1 30); do
  if docker exec "$PG" pg_isready -U luban -d luban >/dev/null 2>&1; then
    ready=1
    break
  fi
  sleep 1
done
if [ "$ready" != 1 ]; then
  docker logs "$PG" >&2 || true
  exit 1
fi

docker run --rm --name "$APP" --network "$NET" \
  -v "$DIR:/work" -w /work \
  -e DATABASE_URL='postgres://luban:luban@luban76-2-pg:5432/luban?sslmode=disable' \
  golang:1.27.1-bookworm bash ./demo.sh