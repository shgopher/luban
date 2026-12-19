#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "$0")" && pwd)"
PG="luban763-pg"
DSN="postgres://postgres:recon123@127.0.0.1:15432/ledger?sslmode=disable"
GOMOD_VOL="${GOMOD_VOL:-/root/go/pkg/mod}"
GOCACHE_VOL="${GOCACHE_VOL:-/root/.cache/go-build}"
ready=0

cleanup() {
  docker rm -f "$PG" >/dev/null 2>&1 || true
}
trap cleanup EXIT

docker rm -f "$PG" >/dev/null 2>&1 || true
docker run -d --name "$PG" \
  -e POSTGRES_PASSWORD=recon123 -e POSTGRES_DB=ledger \
  -p 127.0.0.1:15432:5432 postgres:16-alpine >/dev/null

for _ in $(seq 1 30); do
  if docker exec "$PG" psql -U postgres -d ledger -tAc 'SELECT 1' >/dev/null 2>&1; then
    ready=1
    break
  fi
  sleep 1
done
if [ "$ready" != 1 ]; then
  echo "PostgreSQL 未就绪，最后 20 行日志：" >&2
  docker logs "$PG" 2>&1 | tail -20 >&2
  exit 1
fi

echo "== 0. 环境 =="
echo "PostgreSQL: $(docker exec "$PG" psql -U postgres -d ledger -tAc 'SHOW server_version')"
echo "Go: $(docker run --rm golang:1.27.1-bookworm go version)"

echo
echo "== 1. 建表并灌入 2026-12-17 数据 =="
docker exec -i "$PG" psql -U postgres -d ledger -v ON_ERROR_STOP=1 -q < "$ROOT/schema.sql"
docker exec -i "$PG" psql -U postgres -d ledger -v ON_ERROR_STOP=1 -q < "$ROOT/seed.sql"
docker exec "$PG" psql -U postgres -d ledger -tAc \
  "SELECT 'platform_txn='||count(*) FROM platform_txn; SELECT 'channel_bill='||count(*) FROM channel_bill;"

echo
echo "== 2. 原理版（Go 标准库，不连数据库）=="
docker run --rm --network none -v "$ROOT/..":/w -w /w \
  -v "$GOMOD_VOL":/go/pkg/mod \
  -v "$GOCACHE_VOL":/root/.cache/go-build \
  golang:1.27.1-bookworm sh -c 'GOTOOLCHAIN=local GO111MODULE=off go run main.go'

echo
echo "== 3. 生产版 dry-run（DRY_RUN=1，只打印计划）=="
docker run --rm --network host \
  -e DRY_RUN=1 -e PG_DSN="$DSN" \
  -v "$ROOT":/w -w /w \
  -v "$GOMOD_VOL":/go/pkg/mod \
  -v "$GOCACHE_VOL":/root/.cache/go-build \
  golang:1.27.1-bookworm sh -c 'GOTOOLCHAIN=local go run . -window 2026-12-17'
docker exec "$PG" psql -U postgres -d ledger -tAc \
  "SELECT 'dry-run 后 voucher='||count(*) FROM voucher; SELECT 'dry-run 后 voucher_entry='||count(*) FROM voucher_entry; SELECT 'dry-run 后 suspense_task='||count(*) FROM suspense_task;"

echo
echo "== 4. 生产版正式运行：窗口 2026-12-17 =="
docker run --rm --network host \
  -e PG_DSN="$DSN" \
  -v "$ROOT":/w -w /w \
  -v "$GOMOD_VOL":/go/pkg/mod \
  -v "$GOCACHE_VOL":/root/.cache/go-build \
  golang:1.27.1-bookworm sh -c 'GOTOOLCHAIN=local go run . -window 2026-12-17'

echo
echo "== 5. 同一窗口重跑（幂等）=="
docker run --rm --network host \
  -e PG_DSN="$DSN" \
  -v "$ROOT":/w -w /w \
  -v "$GOMOD_VOL":/go/pkg/mod \
  -v "$GOCACHE_VOL":/root/.cache/go-build \
  golang:1.27.1-bookworm sh -c 'GOTOOLCHAIN=local go run . -window 2026-12-17'

echo
echo "== 6. 失败路径 1：渠道账单重复投递 =="
set +e
out=$(docker exec -i "$PG" psql -U postgres -d ledger -v ON_ERROR_STOP=1 \
  -c "INSERT INTO channel_bill (trade_no, amount_cents, status, bill_date) VALUES ('P06', 30000, 'SUCCESS', '2026-12-17');" 2>&1)
rc=$?
set -e
printf '%s\n' "$out"
echo "直接插入退出码=${rc}（预期非 0）"
docker exec -i "$PG" psql -U postgres -d ledger -v ON_ERROR_STOP=1 -q \
  -c "INSERT INTO channel_bill (trade_no, amount_cents, status, bill_date) VALUES ('P06', 30000, 'SUCCESS', '2026-12-17') ON CONFLICT (trade_no) DO NOTHING;"
docker exec "$PG" psql -U postgres -d ledger -tAc \
  "SELECT '重投后 channel_bill='||count(*) FROM channel_bill;"

echo
echo "== 7. 失败路径 2：借贷不平衡凭证在 COMMIT 被拒 =="
set +e
out=$(docker exec -i "$PG" psql -U postgres -d ledger -v ON_ERROR_STOP=1 <<'SQL' 2>&1
BEGIN;
INSERT INTO voucher(voucher_no, biz_key, cause_code, origin_voucher, trade_no)
VALUES ('CZ-BAD', 'BAD:1', 'TEST', NULL, 'BAD');
INSERT INTO voucher_entry(voucher_no, line_no, account_code, direction, amount_cents)
VALUES ('CZ-BAD', 1, '2001', 'D', 100);
COMMIT;
SQL
)
rc=$?
set -e
printf '%s\n' "$out"
echo "COMMIT 退出码=${rc}（预期非 0）"
docker exec "$PG" psql -U postgres -d ledger -tAc \
  "SELECT 'CZ-BAD 残留凭证='||count(*) FROM voucher WHERE voucher_no='CZ-BAD'; SELECT '凭证总行数='||count(*) FROM voucher_entry;"

echo
echo "== 8. 收尾状态 =="
docker exec "$PG" psql -U postgres -d ledger \
  -c "SELECT voucher_no, cause_code, origin_voucher FROM voucher ORDER BY voucher_no;" \
  -c "SELECT task_id, trade_no, kind, amount_cents, owner, due_date, status FROM suspense_task ORDER BY task_id;" \
  -c "SELECT run_id, window_date, matched_cnt, diff_cnt, new_voucher_cnt, existing_voucher_cnt, new_task_cnt, existing_task_cnt FROM recon_run ORDER BY run_id;"

echo
echo "容器 luban763-pg 已在退出时清理。"