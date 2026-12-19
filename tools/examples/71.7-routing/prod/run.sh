#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"
NAME=luban717-pg
PORT=15417
docker rm -f "$NAME" >/dev/null 2>&1 || true
docker run -d --name "$NAME" -e POSTGRES_PASSWORD=postgres -p 127.0.0.1:${PORT}:5432 postgres:16-alpine >/dev/null
until docker exec "$NAME" psql -U postgres -c "select 1" >/dev/null 2>&1; do sleep 0.3; done
docker exec -i "$NAME" psql -U postgres -v ON_ERROR_STOP=1 -q < prod.sql
docker rm -f "$NAME" >/dev/null