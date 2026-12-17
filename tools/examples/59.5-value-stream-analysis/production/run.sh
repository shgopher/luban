#!/usr/bin/env bash
# 启动 PostgreSQL 16 容器、建表建视图、导入基线数据并出报告
set -euo pipefail
cd "$(dirname "$0")"
EXAMPLE_DIR="$(cd .. && pwd)"
docker rm -f luban595-pg >/dev/null 2>&1 || true
docker run -d --name luban595-pg \
  -e POSTGRES_PASSWORD=vsm -e POSTGRES_DB=vsm \
  -v "$EXAMPLE_DIR":/work postgres:16-alpine >/dev/null
for i in $(seq 1 30); do
  docker exec luban595-pg pg_isready -U postgres -d vsm >/dev/null 2>&1 && break
  sleep 1
done
docker exec -i luban595-pg psql -U postgres -d vsm -v ON_ERROR_STOP=1 -f /work/production/sql/schema.sql
./report.sh