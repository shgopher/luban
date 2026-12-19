#!/usr/bin/env bash
# 在 Docker 里用 PostgreSQL 16 跑通 74.4 生产版：归因重算 + 扣量台账。
# 依赖：docker；镜像 postgres:16-alpine。结束时自动 docker rm -f。
set -euo pipefail
cd "$(dirname "$0")"
NAME=luban744pg
IMAGE=postgres:16-alpine

cleanup() { docker rm -f "$NAME" >/dev/null 2>&1 || true; }
trap cleanup EXIT
cleanup

docker run -d --rm --name "$NAME" \
  -e POSTGRES_PASSWORD=luban744 \
  -e POSTGRES_DB=attribution \
  "$IMAGE" >/dev/null

# 初始化阶段 postgres 会先起一个临时实例再重启，所以先等它彻底稳定再连
sleep 3
for _ in $(seq 1 30); do
  if docker exec "$NAME" psql -U postgres -d attribution -Atqc "SELECT 1" >/dev/null 2>&1; then
    break
  fi
  sleep 1
done

psql_exec() {
  docker exec -i "$NAME" psql -U postgres -d attribution -X -P pager=off -v ON_ERROR_STOP=1 "$@"
}

mkdir -p raw
psql_exec -c "SELECT version();" < /dev/null | tee raw/00-version.txt
psql_exec < sql/schema.sql > /dev/null
psql_exec < sql/seed.sql > /dev/null

echo "=== 1. 归因窗口计数（168h vs 720h）==="
psql_exec < sql/window.sql | tee raw/01-window.txt

echo "=== 2. 首次归因（7 天窗口 last-click）==="
psql_exec < sql/attribute_last_click.sql | tee raw/02-attribution-initial.txt

echo "=== 3. 迟到点击 t7 到达 ==="
psql_exec < sql/late_click.sql

echo "=== 4. 失败路径：只 UPSERT 不删旧渠道行 ==="
psql_exec < sql/upsert_bug.sql | tee raw/03-late-click-bug.txt

echo "=== 5. 重算归因（先删旧行，再写新行，同一事务）==="
psql_exec < sql/attribute_last_click.sql | tee raw/04-attribution-recalc.txt

echo "=== 6. 作弊设备识别 ==="
psql_exec < sql/fraud_detect.sql | tee raw/05-fraud-detection.txt

echo "=== 7. 扣量第一次执行 ==="
psql_exec < sql/deduct.sql | tee raw/06-deduction-first.txt

echo "=== 8. 扣量第二次执行（幂等）==="
psql_exec < sql/deduct.sql | tee raw/07-deduction-second.txt

echo "=== 9. 失败路径：负数金额触发 CHECK，ROLLBACK 撤销整笔事务 ==="
psql_exec < sql/rollback.sql 2>&1 | tee raw/08-rollback.txt

echo "=== 10. 渠道申诉：撤销一笔扣量 ==="
psql_exec < sql/reversal.sql | tee raw/09-reversal.txt