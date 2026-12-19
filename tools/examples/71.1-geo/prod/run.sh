#!/bin/bash
# 71.1 生产版演示：起一个 PostgreSQL 16，灌 prod.sql，打印真实输出。
# 用法：cd tools/examples/71.1-geo/prod && ./run.sh
set -euo pipefail
NAME=luban711-pg
docker rm -f "$NAME" >/dev/null 2>&1 || true
docker run -d --name "$NAME" \
  -e POSTGRES_PASSWORD=luban711 -e POSTGRES_DB=geo \
  postgres:16-alpine postgres -c shared_buffers=48MB -c max_connections=20 -c fsync=off >/dev/null
for _ in $(seq 1 90); do
  docker exec "$NAME" pg_isready -U postgres >/dev/null 2>&1 && break
  sleep 1
done
docker exec -i "$NAME" psql -U postgres -d geo -v ON_ERROR_STOP=1 < prod.sql
docker rm -f "$NAME" >/dev/null
