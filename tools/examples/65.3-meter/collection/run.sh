#!/usr/bin/env bash
# 65.3「收款、催收、发票与税务」附加示例一键复现：
# 原理版（纯 Go）+ 生产版（PostgreSQL 16.16）
set -uo pipefail
DIR="$(cd "$(dirname "$0")" && pwd)"
ROOT="$(cd "$DIR/.." && pwd)"
cd "$ROOT"
mkdir -p raw

PG=luban653c-pg
GO=(docker run --rm -v "$ROOT:/src" -v /tmp/luban653-gocache2:/tmp/gocache -w /src -e GOCACHE=/tmp/gocache golang:1.27.1-bookworm)

echo "[1/3] 原理版：收款核销 / 催收分级 / 发票红冲 / 税率"
"${GO[@]}" bash -c 'go version; gofmt -l collection/principle; go vet ./collection/principle && go run ./collection/principle' \
  > raw/11-principle-collection.txt 2>&1

echo "[2/3] 启动 PostgreSQL 16 并建表"
docker rm -f "$PG" >/dev/null 2>&1 || true
docker run -d --name "$PG" -e POSTGRES_PASSWORD=postgres -e TZ=UTC \
  -p 127.0.0.1:15433:5432 postgres:16-alpine >/dev/null
for i in $(seq 1 60); do
  docker exec "$PG" pg_isready -U postgres >/dev/null 2>&1 && break
  sleep 1
done

echo "[3/3] 生产版：发票、回款核销、催收停服、红冲"
{
  echo "== 环境 =="
  docker exec "$PG" postgres --version
  echo
  docker exec -i "$PG" psql -U postgres -X -q -At -v ON_ERROR_STOP=1 < collection/prod/schema.sql
  docker exec -i "$PG" psql -U postgres -X -q -At -v ON_ERROR_STOP=1 -f - < collection/prod/flow.sql
} > raw/12-prod-collection.txt 2>&1

docker rm -f "$PG" >/dev/null 2>&1 || true
rm -rf /tmp/luban653-gocache2
echo "完成：raw/11-principle-collection.txt、raw/12-prod-collection.txt；容器 $PG 已删除"