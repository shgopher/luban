#!/usr/bin/env bash
# 启动 PostgreSQL 16、导入 schema + seed，并编译门禁二进制（远程 Docker 实测用）
set -euo pipefail
cd "$(dirname "$0")"

NET=luban601-net
PG=luban601-pg
IMG_PG=postgres:16-alpine
IMG_GO=golang:1.27.1-bookworm
DSN="postgres://postgres:luban601@luban601-pg:5432/platform?sslmode=disable"

docker network inspect "$NET" >/dev/null 2>&1 || docker network create "$NET" >/dev/null
docker rm -f "$PG" >/dev/null 2>&1 || true
docker run -d --name "$PG" --network "$NET" \
  -e POSTGRES_PASSWORD=luban601 -e POSTGRES_DB=platform "$IMG_PG" >/dev/null

# 等数据库就绪（最多 120 秒；远程 1 核主机初始化可能很慢）
for i in $(seq 1 120); do
  if docker exec "$PG" pg_isready -h 127.0.0.1 -U postgres -d platform >/dev/null 2>&1; then break; fi
  sleep 1
done
docker exec "$PG" pg_isready -h 127.0.0.1 -U postgres -d platform

docker exec -i "$PG" psql -U postgres -d platform -v ON_ERROR_STOP=1 < schema.sql
docker exec -i "$PG" psql -U postgres -d platform -v ON_ERROR_STOP=1 < seed.sql

# 编译门禁：静态二进制，之后用 alpine 容器直接跑
mkdir -p .gocache
docker run --rm --network "$NET" -v "$PWD":/work -v "$PWD/.gocache":/gocache -w /work \
  -e GOCACHE=/gocache -e GOMAXPROCS=1 -e GOPROXY=https://proxy.golang.org,direct \
  "$IMG_GO" sh -c 'if [ ! -f go.mod ]; then go mod init luban601/gate; fi && go mod tidy && CGO_ENABLED=0 go build -o gate .'

echo "postgres: $(docker exec "$PG" postgres --version)"
echo "gate built: $(ls -l gate | awk '{print $5}') bytes"
echo "DSN=$DSN"