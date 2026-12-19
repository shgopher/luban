#!/usr/bin/env bash
# 75.10 跨境物流与关务 示例一键复现：原理版（纯 Go）+ 生产版（PostgreSQL 16）
set -uo pipefail
DIR="$(cd "$(dirname "$0")" && pwd)"
cd "$DIR"
mkdir -p raw

PG=luban7510-pg
GO=(docker run --rm -v "$DIR:/src" -v /tmp/luban7510-gocache:/tmp/gocache -w /src -e GOCACHE=/tmp/gocache golang:1.27.1-bookworm)

{
  echo "== 环境 =="
  uname -srm
  docker version --format 'Docker {{.Server.Version}}'
  echo -n "Go: "; "${GO[@]}" go version
  echo -n "PostgreSQL: "; docker run --rm postgres:16-alpine postgres --version
} > raw/00-env.txt 2>&1

echo "[1/3] 原理版：HS 归类 + 申报要素校验 + 到岸完税价格与税费 + 贸易术语"
"${GO[@]}" bash -c 'go version; gofmt -l principle; go vet ./principle && go run ./principle' > raw/01-principle.txt 2>&1

echo "[2/3] 启动 PostgreSQL 16 并建表"
docker rm -f "$PG" >/dev/null 2>&1 || true
docker run -d --name "$PG" -e POSTGRES_PASSWORD=postgres -e TZ=UTC postgres:16-alpine >/dev/null
for i in $(seq 1 60); do
  [ "$(docker exec "$PG" psql -U postgres -X -At -c 'select 1' 2>/dev/null)" = "1" ] && break
  sleep 1
done

echo "[3/3] 生产版：归类、申报校验、申报算税、错归对照、作废更正、放行、贸易术语"
{
  echo "== 环境 =="
  docker exec "$PG" postgres --version
  echo
  docker exec -i "$PG" psql -U postgres -X -q -At -v ON_ERROR_STOP=1 < prod/schema.sql
  docker exec -i "$PG" sh -c 'psql -U postgres -X -q -At -f - 2>&1' < prod/flow.sql
} > raw/02-prod.txt 2>&1

docker rm -f "$PG" >/dev/null 2>&1 || true
rm -rf /tmp/luban7510-gocache
echo "完成：raw/00-env.txt、raw/01-principle.txt、raw/02-prod.txt；容器 $PG 已删除"