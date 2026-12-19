#!/usr/bin/env bash
# 在 Docker 里用 PostgreSQL 16 跑通 75.5 生产版：退货处置与赔付台账。
# 依赖：docker；镜像 postgres:16-alpine（PostgreSQL 16.16）。结束时自动 docker rm -f。
set -euo pipefail
cd "$(dirname "$0")"
NAME=luban755pg-$$
IMAGE=postgres@sha256:74da1b01945a2d0fa0970e7fdcb172e5b8efc45f87d0ead19be6f95f0c0e663d

cleanup() { docker rm -f "$NAME" >/dev/null 2>&1 || true; }
trap cleanup EXIT
cleanup

docker run -d --rm --name "$NAME" \
  -e POSTGRES_PASSWORD=luban755 \
  -e POSTGRES_DB=reverse \
  "$IMAGE" >/dev/null

# 初始化阶段 postgres 会先起一个临时实例再重启，所以先等它彻底稳定再连
sleep 3
for _ in $(seq 1 30); do
  if docker exec "$NAME" psql -U postgres -d reverse -Atqc "SELECT 1" >/dev/null 2>&1; then
    break
  fi
  sleep 1
done

psql_exec() {
  docker exec -i "$NAME" psql -U postgres -d reverse -X -P pager=off -v ON_ERROR_STOP=1 "$@"
}

mkdir -p raw
psql_exec -c "SELECT version();" < /dev/null | tee raw/00-version.txt
psql_exec < sql/schema.sql > /dev/null
psql_exec < sql/seed.sql > /dev/null

echo "=== 1. 按原因定去向、质检落库、登记回收 ==="
psql_exec < sql/disposition.sql | tee raw/01-disposition.txt

echo "=== 2. 失败路径一：退款请求重试（无唯一约束 vs 幂等键）==="
psql_exec < sql/idempotency.sql | tee raw/02-idempotency.txt

echo "=== 3. 失败路径二：质检改判、冲正、CHECK 回滚 ==="
psql_exec < sql/regrade.sql 2>&1 | tee raw/03-regrade.txt

echo "=== 4. 失败路径三：赔付规则版本化与申诉退回 ==="
psql_exec < sql/rule_version.sql | tee raw/04-rule-version.txt

echo "=== 5. 对账：质检回收 = 台账净回收 ==="
psql_exec < sql/reconcile.sql | tee raw/05-reconcile.txt
