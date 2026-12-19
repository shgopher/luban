#!/usr/bin/env bash
# 在 Docker 里用 PostgreSQL 16 跑通 75.4 生产版：运单、轨迹事件、ETA 重算与异常告警。
# 依赖：docker；镜像 postgres:16-alpine。结束时自动 docker rm -f。
set -euo pipefail
cd "$(dirname "$0")"
NAME=luban754pg
IMAGE=postgres:16-alpine

cleanup() { docker rm -f "$NAME" >/dev/null 2>&1 || true; }
trap cleanup EXIT
cleanup

docker run -d --rm --name "$NAME" \
  -e POSTGRES_PASSWORD=luban754 \
  -e POSTGRES_DB=tms \
  "$IMAGE" >/dev/null

# 初始化阶段 postgres 会先起一个临时实例再重启，所以先等它彻底稳定再连
sleep 3
for _ in $(seq 1 30); do
  if docker exec "$NAME" psql -U postgres -d tms -Atqc "SELECT 1" >/dev/null 2>&1; then
    break
  fi
  sleep 1
done

psql_exec() {
  docker exec -i "$NAME" psql -U postgres -d tms -X -P pager=off -v ON_ERROR_STOP=1 "$@"
}

mkdir -p raw
psql_exec -c "SELECT version();" < /dev/null | tee raw/00-version.txt
psql_exec < sql/01-schema.sql > /dev/null
psql_exec < sql/02-seed.sql > /dev/null

echo "=== 1. 初始 ETA（分段 P50 + 已发生段实际值）==="
psql_exec < sql/03-initial-eta.sql | tee raw/01-initial-eta.txt

echo "=== 2. 断网续传的迟到扫描：event_id 最大但 occurred_at 更早 ==="
psql_exec < sql/04-late-event-bug.sql | tee raw/02-late-event-bug.txt

echo "=== 3. 按发生时间重算 ETA（先删后写，幂等）==="
psql_exec < sql/05-recompute.sql | tee raw/03-recompute.txt

echo "=== 4. 超过 48h 无新扫描的异常运单 ==="
psql_exec < sql/06-exception-alert.sql | tee raw/04-exception-alert.txt

echo "=== 5. 错扫签收事件，w1 的 ETA 被拉到 59h ==="
psql_exec < sql/07-bad-sign-scan.sql | tee raw/05-bad-sign-scan.txt

echo "=== 6. 作废错扫事件并重算（可退）==="
psql_exec < sql/08-void-reversal.sql | tee raw/06-void-reversal.txt

echo "=== 7. 失败路径：负 ETA 触发 CHECK，整笔回滚 ==="
psql_exec < sql/09-rollback.sql 2>&1 | tee raw/07-rollback.txt