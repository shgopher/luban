#!/usr/bin/env bash
# 69.6 设备生命周期与台账 示例一键复现：原理版（纯 Go）+ 生产版（PostgreSQL 16.16）
set -uo pipefail
DIR="$(cd "$(dirname "$0")" && pwd)"
cd "$DIR"
mkdir -p raw

PG=luban696-pg
GO=(docker run --rm -v "$DIR:/src" -v /tmp/luban696-gocache:/tmp/gocache -w /src -e GOCACHE=/tmp/gocache golang:1.27.1-bookworm)

echo "[1/3] 原理版：纯 Go 设备生命周期状态机与台账"
"${GO[@]}" bash -c 'go version; gofmt -l principle; go vet ./principle && go run ./principle' \
  > raw/01-principle.txt 2>&1

{
  echo "== 环境 =="
  uname -srm
  docker version --format 'Docker {{.Server.Version}}'
  echo -n "Go: "; "${GO[@]}" go version
  echo -n "PostgreSQL: "; docker run --rm postgres:16-alpine postgres --version
} > raw/00-env.txt 2>&1

echo "[2/3] 启动 PostgreSQL 16 并建表"
docker rm -f "$PG" >/dev/null 2>&1 || true
docker run -d --name "$PG" -e POSTGRES_PASSWORD=postgres -e TZ=UTC \
  -p 127.0.0.1:15469:5432 postgres:16-alpine >/dev/null
for i in $(seq 1 60); do
  docker exec "$PG" pg_isready -U postgres >/dev/null 2>&1 && break
  sleep 1
done

echo "[3/3] 生产版：批量导入、激活幂等、绑定/转移、退役与保留期清理"
{
  echo "== 环境 =="
  docker exec "$PG" postgres --version
  echo
  docker exec -i "$PG" psql -U postgres -X -q -At -v ON_ERROR_STOP=1 < prod/schema.sql
  docker exec -i "$PG" psql -U postgres -X -q -At -f - < prod/flow.sql
  echo
  echo "== 10) 可退：迁移前备份 → 错误迁移 → pg_restore 还原 =="
  docker exec "$PG" pg_dump -U postgres -Fc -f /tmp/before.dump postgres
  echo "  备份大小 $(docker exec "$PG" stat -c %s /tmp/before.dump) 字节（pg_dump -Fc）"
  echo "  -- 模拟一版有问题的迁移：新增 bad_no_bound 约束（NOT VALID）--"
  docker exec "$PG" psql -U postgres -X -q -At -c "ALTER TABLE device ADD CONSTRAINT bad_no_bound CHECK (state <> 'bound') NOT VALID"
  docker exec "$PG" psql -U postgres -X -q -At -c "UPDATE device SET owner_name = owner_name WHERE state = 'bound'" 2>&1 || true
  echo "  -- 触发回滚：pg_restore --clean --if-exists 还原到迁移前 --"
  docker exec "$PG" pg_restore -U postgres -d postgres --clean --if-exists /tmp/before.dump 2>&1 | tail -2 || true
  echo "  -- 还原后检查 --"
  docker exec "$PG" psql -U postgres -X -q -At -c "SELECT '  bound 设备数=' || count(*) FROM device WHERE state = 'bound'"
  docker exec "$PG" psql -U postgres -X -q -At -c "SELECT '  bad_no_bound 约束残留=' || count(*) FROM pg_constraint WHERE conname = 'bad_no_bound'"
  docker exec "$PG" psql -U postgres -X -q -At -c "SELECT '  台账条数=' || count(*) FROM device_event"
} > raw/02-prod.txt 2>&1

docker rm -f "$PG" >/dev/null 2>&1 || true
rm -rf /tmp/luban696-gocache
echo "完成：raw/00-env.txt、raw/01-principle.txt、raw/02-prod.txt；容器 $PG 已删除"