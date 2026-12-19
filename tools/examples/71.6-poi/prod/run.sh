#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"
NAME=luban716-pg
PORT=15416
docker rm -f "$NAME" >/dev/null 2>&1 || true
docker run -d --name "$NAME" -e POSTGRES_PASSWORD=postgres -p 127.0.0.1:${PORT}:5432 postgres:16-alpine >/dev/null
until docker exec "$NAME" pg_isready -U postgres >/dev/null 2>&1; do sleep 0.2; done
docker exec -i "$NAME" psql -U postgres -v ON_ERROR_STOP=1 -q < prod.sql
docker rm -f "$NAME" >/dev/null